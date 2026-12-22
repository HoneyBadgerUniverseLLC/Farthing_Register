// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package msisam

import (
	"context"
	"fmt"
)

// rowLayout describes the parts of a row that are shared by all of its columns.
type rowLayout struct {
	columnCount int
	fixedEnd    int
	nullMask    []byte
	// variables holds the offset table of the row's variable length columns.
	// Entry n is where column n starts and entry n+1 is where it ends, both
	// relative to the start of the row.
	variables []int
}

// variableCount returns the number of variable length columns in the row.
func (layout rowLayout) variableCount() int {
	if layout.variables == nil {
		return 0
	}

	return len(layout.variables) - 1
}

// rowLayoutAt reads the layout of the row that starts at the specified offset.
func rowLayoutAt(page []byte, start, size int) (rowLayout, bool) {
	if size < rowHeaderSize+4 || start < 0 || size > len(page)-start {
		return rowLayout{}, false
	}

	end := start + size - 1
	columnCount, ok := readU16(page, start)

	if !ok || columnCount == 0 || columnCount > maxColumnCount {
		return rowLayout{}, false
	}

	maskSize := (columnCount + 7) / 8
	maskOffset := end - maskSize + 1

	if maskOffset <= start+rowHeaderSize {
		return rowLayout{}, false
	}

	layout := rowLayout{
		columnCount: columnCount,
		nullMask:    page[maskOffset : end+1],
	}

	variableCount, ok := readU16(page, maskOffset-2)

	if !ok || variableCount > columnCount {
		return rowLayout{}, false
	}

	// The trailer includes the end-of-data offset, variable offsets, count
	// and null mask. Never allow a field to overlap that metadata.
	table := maskOffset - 4
	trailerStart := table - variableCount*2
	if trailerStart < start+rowHeaderSize {
		return rowLayout{}, false
	}
	payloadEnd := trailerStart - start
	layout.fixedEnd = payloadEnd
	if variableCount > 0 {
		layout.variables = make([]int, variableCount+1)
		for index := range layout.variables {
			offset, ok := readU16(page, table-index*2)
			if !ok || offset < rowHeaderSize || offset > payloadEnd ||
				(index > 0 && offset < layout.variables[index-1]) {
				return rowLayout{}, false
			}
			layout.variables[index] = offset
		}
		layout.fixedEnd = layout.variables[0]
	}

	return layout, true
}

// crackRow splits the row that starts at the specified offset into the fields
// of the specified table definition.
func (d *Database) crackRow(definition *Definition, page []byte, start, size int) ([]Field, error) {
	layout, ok := rowLayoutAt(page, start, size)

	if !ok {
		return nil, ErrCorruptRow
	}

	variableCount := layout.variableCount()
	fixedCount := layout.columnCount - variableCount
	fixedFound := 0
	fields := make([]Field, len(definition.Columns))

	for index, column := range definition.Columns {
		field := Field{Column: column}
		byteIndex := column.Number / 8
		bit := byte(1) << (column.Number % 8)

		// A set bit means the column holds a value; a clear bit means it is
		// null, except for a bool, whose value is the bit itself.
		notNull := byteIndex < len(layout.nullMask) && layout.nullMask[byteIndex]&bit != 0
		field.Null = !notNull

		// A fixed column occupies its slot whether or not it holds a value, so
		// the slot counter advances for null columns too.
		fixed := column.Fixed && fixedFound < fixedCount

		if column.Fixed {
			fixedFound++
		}

		switch {
		case field.Null && column.Type != ColumnTypeBool:
		case fixed:
			begin := rowHeaderSize + column.Offset

			if column.Type != ColumnTypeBool {
				if column.Size <= 0 || begin < rowHeaderSize || begin > layout.fixedEnd || column.Size > layout.fixedEnd-begin {
					return nil, fmt.Errorf("%w: fixed column %s exceeds row payload", ErrCorruptRow, column.Name)
				}
				field.Data = page[start+begin : start+begin+column.Size]
			}
		case !column.Fixed && column.VariableIndex < variableCount:
			begin := layout.variables[column.VariableIndex]
			end := layout.variables[column.VariableIndex+1]

			if begin >= 0 && end >= begin && end <= size {
				field.Data = page[start+begin : start+end]
			}
		}

		fields[index] = field
	}

	return fields, nil
}

// EachRow calls visit once for every live row of the table, in storage order.
// Rows the engine has deleted or left as pointers to a relocated row are
// resolved or skipped, and rows that do not decode are skipped and recorded in
// the database's diagnostics when one is attached. The context is checked
// between rows, so a cancelled context stops the walk with its error. The
// fields passed to visit alias the database buffer and must not be modified.
func (d *Database) EachRow(ctx context.Context, definition *Definition, visit func(fields []Field) error) error {
	if definition == nil || definition.Page <= 0 {
		return ErrCorruptDefinition
	}

	// Resolved addresses identify physical data, not matching transaction values.
	// A relocated row can be reached via multiple live slots.
	seen := make(map[*byte]struct{})
	for _, page := range d.dataPagesOf(definition.Page) {
		buffer := d.Page(page)
		count, ok := readU16(buffer, rowCountOffset)

		if !ok || count > (len(buffer)-rowStartTable)/2 {
			return fmt.Errorf("%w: invalid row count on data page %d", ErrCorruptRow, page)
		}

		for index := 0; index < count; index++ {
			if err := ctx.Err(); err != nil {
				return err
			}

			// A deleted row is part of normal database operation and is not a
			// decoding problem, so it is skipped without a diagnostic.
			flags, _ := readU16(buffer, rowStartTable+index*2)

			if flags&rowDeletedFlag != 0 {
				continue
			}

			rowPage, start, size, ok := d.resolveRow(buffer, index)

			if !ok {
				if d.diagnostics != nil {
					d.diagnostics.recordUnresolvedRow(definition.Page, page, index)
				}

				continue
			}

			identity := &rowPage[start]
			if _, exists := seen[identity]; exists {
				if d.diagnostics != nil {
					d.diagnostics.recordRowAlias(definition.Page, page, index)
				}
				continue
			}
			seen[identity] = struct{}{}
			fields, err := d.crackRow(definition, rowPage, start, size)

			if err != nil {
				if d.diagnostics != nil {
					d.diagnostics.recordRow(definition.Page, page, index, err)
				}

				continue
			}

			if err := visit(fields); err != nil {
				return err
			}
		}
	}

	return nil
}

// resolveRow returns the page, offset and length of the live row in the
// specified slot, following a row that was relocated to another page.
func (d *Database) resolveRow(page []byte, slot int) ([]byte, int, int, bool) {
	start, size, ok := rowBounds(page, slot)
	if !ok || size <= 0 {
		return nil, 0, 0, false
	}
	flags, _ := readU16(page, rowStartTable+slot*2)
	if flags&rowDeletedFlag != 0 {
		return nil, 0, 0, false
	}
	if flags&rowLookupFlag == 0 {
		return page, start, size, true
	}

	// Relocation pointers must remain within the same table. A target may
	// itself be a lookup slot; walk a bounded chain without decoding pointers
	// as data or following cycles. Deleted target slots may still store a
	// live relocated payload; only the originating deleted row is excluded.
	owner, ok := readU32(page, pageLinkOffset)
	if !ok {
		return nil, 0, 0, false
	}
	seen := make(map[*byte]bool)
	for depth := 0; depth < 64; depth++ {
		if size < 4 || seen[&page[start]] {
			return nil, 0, 0, false
		}
		seen[&page[start]] = true
		reference, ok := readU32(page, start)
		if !ok {
			return nil, 0, 0, false
		}
		index, targetSlot := int(reference>>8), int(reference&0xff)
		if !d.IsValidPageIndex(index) || d.PageType(index) != PageTypeData {
			return nil, 0, 0, false
		}
		target := d.Page(index)
		targetOwner, ok := readU32(target, pageLinkOffset)
		if !ok || targetOwner != owner {
			return nil, 0, 0, false
		}
		start, size, ok = rowBounds(target, targetSlot)
		if !ok || size <= 0 {
			return nil, 0, 0, false
		}
		flags, _ = readU16(target, rowStartTable+targetSlot*2)
		if flags&rowLookupFlag == 0 {
			return target, start, size, true
		}
		page = target
	}
	return nil, 0, 0, false

}

// dataPagesOf returns the pages that hold the rows of the specified table, in
// page order. A data page names the definition page of the table it belongs to.
func (d *Database) dataPagesOf(definition int) []int {
	if d.dataPages == nil {
		pages := make(map[int][]int)

		for page := 1; page < d.pageCount; page++ {
			if d.PageType(page) != PageTypeData {
				continue
			}

			owner, _ := readU32(d.Page(page), pageLinkOffset)
			pages[int(owner)] = append(pages[int(owner)], page)
		}

		d.dataPages = pages
	}

	return d.dataPages[definition]
}
