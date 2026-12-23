// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package msmoney

import (
	"bytes"
	"fmt"
	"io"
	"testing"

	"github.com/abemedia/go-cabinet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/James-HoneyBadger/honey-ledger/pkg/converters/msmoney/msisam"
	"github.com/James-HoneyBadger/honey-ledger/pkg/converters/msmoney/synthetic"
)

// memoryWriteSeeker backs a cabinet written entirely in memory, so the tests do
// not touch the filesystem.
type memoryWriteSeeker struct {
	buffer []byte
	offset int64
}

func (w *memoryWriteSeeker) Write(data []byte) (int, error) {
	end := w.offset + int64(len(data))

	if end > int64(len(w.buffer)) {
		w.buffer = append(w.buffer, make([]byte, end-int64(len(w.buffer)))...)
	}

	copy(w.buffer[w.offset:], data)
	w.offset = end

	return len(data), nil
}

func (w *memoryWriteSeeker) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		w.offset = offset
	case io.SeekCurrent:
		w.offset += offset
	case io.SeekEnd:
		w.offset = int64(len(w.buffer)) + offset
	}

	return w.offset, nil
}

// buildBackupArchive writes a cabinet holding the given members with the given
// compression, which is what a Microsoft Money backup file is.
func buildBackupArchive(t testing.TB, compression cabinet.Compression, members map[string][]byte, order []string) []byte {
	t.Helper()

	writer := &memoryWriteSeeker{}
	cabinetWriter := cabinet.NewWriter(writer)

	require.NoError(t, cabinetWriter.SetCompression(compression))

	for _, name := range order {
		fileWriter, err := cabinetWriter.Create(name)
		require.NoError(t, err)

		_, err = fileWriter.Write(members[name])
		require.NoError(t, err)
	}

	require.NoError(t, cabinetWriter.Close())

	return writer.buffer
}

// sampleMoneyDatabase returns bytes that begin like a Microsoft Money data file.
func sampleMoneyDatabase(t testing.TB) []byte {
	t.Helper()

	database := make([]byte, 4096)
	copy(database[4:], []byte(msisam.Magic))

	for index := 4 + len(msisam.Magic); index < len(database); index++ {
		database[index] = byte(index % 251)
	}

	return database
}

func TestIsMicrosoftMoneyBackupFile(t *testing.T) {
	testCases := []struct {
		name     string
		data     []byte
		expected bool
	}{
		{name: "cabinet signature", data: []byte("MSCF\x00\x00\x00\x00"), expected: true},
		{name: "money database", data: append([]byte("\x00\x01\x00\x00"), []byte(msisam.Magic)...), expected: false},
		{name: "zip file", data: []byte("PK\x03\x04"), expected: false},
		{name: "empty", data: []byte{}, expected: false},
		{name: "truncated signature", data: []byte("MSC"), expected: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, IsMicrosoftMoneyBackupFile(testCase.data))
		})
	}
}

func TestExtractMicrosoftMoneyDatabaseFromBackup(t *testing.T) {
	database := sampleMoneyDatabase(t)

	compressions := map[string]cabinet.Compression{
		"mszip": cabinet.MSZIP,
		"lzx":   cabinet.LZXWindow(21),
	}

	for name, compression := range compressions {
		t.Run(name, func(t *testing.T) {
			// Money names the member after the database it holds, not with a .mny
			// extension, so extraction cannot rely on the name.
			archive := buildBackupArchive(t, compression, map[string][]byte{
				"mbf943E.tmp": database,
			}, []string{"mbf943E.tmp"})

			assert.True(t, IsMicrosoftMoneyBackupFile(archive))

			extracted, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), archive)
			require.NoError(t, err)
			assert.Equal(t, database, extracted)
			assert.True(t, IsMicrosoftMoneyDataFile(extracted))
		})
	}
}

func TestUnwrapMicrosoftMoneyDatabase(t *testing.T) {
	database := sampleMoneyDatabase(t)

	t.Run("backup", func(t *testing.T) {
		archive := buildBackupArchive(t, cabinet.MSZIP, map[string][]byte{
			"mbf943E.tmp": database,
		}, []string{"mbf943E.tmp"})

		unwrapped, err := UnwrapMicrosoftMoneyDatabase(newTestContext(), archive)
		require.NoError(t, err)
		assert.Equal(t, database, unwrapped)
	})

	t.Run("unwrapped database", func(t *testing.T) {
		unwrapped, err := UnwrapMicrosoftMoneyDatabase(newTestContext(), database)
		require.NoError(t, err)
		assert.Equal(t, database, unwrapped)
	})

	t.Run("corrupt backup", func(t *testing.T) {
		archive := append([]byte("MSCF"), bytes.Repeat([]byte{0}, 32)...)

		_, err := UnwrapMicrosoftMoneyDatabase(newTestContext(), archive)
		assert.ErrorIs(t, err, ErrBackupFileNotReadable)
	})
}

func TestExtractMicrosoftMoneyDatabaseFromBackupSkipsOtherMembers(t *testing.T) {
	database := sampleMoneyDatabase(t)

	archive := buildBackupArchive(t, cabinet.MSZIP, map[string][]byte{
		"readme.txt":  []byte("this member is not a database"),
		"mbf1A2B.tmp": database,
	}, []string{"readme.txt", "mbf1A2B.tmp"})

	extracted, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), archive)
	require.NoError(t, err)
	assert.Equal(t, database, extracted)
}

func TestExtractMicrosoftMoneyDatabaseFromBackupWithoutDatabase(t *testing.T) {
	archive := buildBackupArchive(t, cabinet.MSZIP, map[string][]byte{
		"readme.txt": []byte("this member is not a database"),
	}, []string{"readme.txt"})

	_, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), archive)
	assert.ErrorIs(t, err, ErrBackupFileNotReadable)
}

func TestExtractMicrosoftMoneyDatabaseFromBackupRejectsCorruptArchive(t *testing.T) {
	archive := append([]byte("MSCF"), bytes.Repeat([]byte{0}, 32)...)

	_, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), archive)
	assert.ErrorIs(t, err, ErrBackupFileNotReadable)
}

func TestExtractMicrosoftMoneyDatabaseFromBackupRejectsOversizedDatabase(t *testing.T) {
	originalLimit := maxMicrosoftMoneyBackupDatabaseSize
	maxMicrosoftMoneyBackupDatabaseSize = 1024
	defer func() {
		maxMicrosoftMoneyBackupDatabaseSize = originalLimit
	}()

	// The member starts with a valid Money header, so only the size cap can
	// reject it.
	database := sampleMoneyDatabase(t)
	require.Greater(t, int64(len(database)), maxMicrosoftMoneyBackupDatabaseSize)

	archive := buildBackupArchive(t, cabinet.MSZIP, map[string][]byte{
		"mbf943E.tmp": database,
	}, []string{"mbf943E.tmp"})

	_, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), archive)
	assert.ErrorIs(t, err, ErrBackupFileTooLarge)
}

func TestExtractMicrosoftMoneyDatabaseFromBackupLeavesInputUntouched(t *testing.T) {
	database := sampleMoneyDatabase(t)

	archive := buildBackupArchive(t, cabinet.MSZIP, map[string][]byte{
		"mbf943E.tmp": database,
	}, []string{"mbf943E.tmp"})

	original := make([]byte, len(archive))
	copy(original, archive)

	extracted, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), archive)
	require.NoError(t, err)

	// Extraction is in-memory and returns a copy: the archive is unchanged and
	// changing the result cannot corrupt it.
	assert.Equal(t, original, archive)

	extracted[0] = 0xFF
	assert.Equal(t, original, archive)
}

func FuzzExtractMicrosoftMoneyDatabaseFromBackup(f *testing.F) {
	for name, compression := range map[string]cabinet.Compression{
		"mszip": cabinet.MSZIP,
		"lzx":   cabinet.LZXWindow(21),
	} {
		archive := buildBackupArchive(f, compression, map[string][]byte{
			"mbf943E.tmp": sampleMoneyDatabase(f),
		}, []string{"mbf943E.tmp"})
		f.Add(archive, name)
	}

	f.Add([]byte("MSCF"), "truncated-signature")
	f.Add([]byte("MSCF\x00\x00\x00\x00"), "header-only")
	f.Add([]byte{}, "empty")
	f.Add([]byte("PK\x03\x04not-a-cabinet"), "zip-signature")

	f.Fuzz(func(t *testing.T, data []byte, _ string) {
		extracted, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), data)
		if err == nil {
			if !IsMicrosoftMoneyDataFile(extracted) {
				t.Fatalf("extraction succeeded but returned bytes that are not a Money database")
			}
		}
	})
}

func FuzzUnwrapMicrosoftMoneyDatabase(f *testing.F) {
	database := sampleMoneyDatabase(f)
	f.Add(database, "database")
	for name, compression := range map[string]cabinet.Compression{
		"mszip": cabinet.MSZIP,
		"lzx":   cabinet.LZXWindow(21),
	} {
		f.Add(buildBackupArchive(f, compression, map[string][]byte{
			"mbf943E.tmp": database,
		}, []string{"mbf943E.tmp"}), name)
	}

	f.Fuzz(func(t *testing.T, data []byte, _ string) {
		unwrapped, err := UnwrapMicrosoftMoneyDatabase(newTestContext(), data)
		if err == nil && IsMicrosoftMoneyBackupFile(data) && !IsMicrosoftMoneyDataFile(unwrapped) {
			t.Fatalf("a backup was unwrapped to bytes that are not a Money database")
		}
	})
}

func TestExtractMicrosoftMoneyDatabaseFromBackupRejectsTooManyMembers(t *testing.T) {
	members := map[string][]byte{}
	order := make([]string, 0, maxMicrosoftMoneyBackupFiles+1)

	for i := 0; i < maxMicrosoftMoneyBackupFiles+1; i++ {
		name := fmt.Sprintf("member%02d.tmp", i)
		members[name] = []byte("not a database")
		order = append(order, name)
	}

	archive := buildBackupArchive(t, cabinet.MSZIP, members, order)

	_, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), archive)
	assert.ErrorIs(t, err, ErrBackupFileNotReadable)
}

func TestExtractMicrosoftMoneyDatabaseFromBackupRejectsTruncatedArchive(t *testing.T) {
	database := sampleMoneyDatabase(t)
	archive := buildBackupArchive(t, cabinet.MSZIP, map[string][]byte{
		"mbf943E.tmp": database,
	}, []string{"mbf943E.tmp"})
	require.Greater(t, len(archive), 64)

	_, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), archive[:len(archive)/2])
	assert.ErrorIs(t, err, ErrBackupFileNotReadable)
}

func TestExtractMicrosoftMoneyDatabaseFromBackupRejectsCorruptDatabaseMember(t *testing.T) {
	// The member carries the Money header, so unwrapping finds it, but the
	// database is truncated; extraction must report an error rather than panic
	// or fabricate transactions.
	database := synthetic.MoneyFile()
	require.Greater(t, len(database), 4096)

	archive := buildBackupArchive(t, cabinet.MSZIP, map[string][]byte{
		"mbf943E.tmp": database[:4096],
	}, []string{"mbf943E.tmp"})

	extracted, err := ExtractMicrosoftMoneyData(newTestContext(), archive)
	assert.Error(t, err)
	assert.Nil(t, extracted)
}

func TestExtractMicrosoftMoneyDatabaseFromBackupLargeMemberWithinLimit(t *testing.T) {
	// A multi-megabyte synthetic database stays inside the documented cap and
	// round-trips through the in-memory cabinet without truncation.
	large := make([]byte, 0, 4<<20)
	large = append(large, sampleMoneyDatabase(t)...)
	large = append(large, bytes.Repeat([]byte{0x5A}, (4<<20)-len(large))...)

	archive := buildBackupArchive(t, cabinet.MSZIP, map[string][]byte{
		"mbf943E.tmp": large,
	}, []string{"mbf943E.tmp"})

	extracted, err := extractMicrosoftMoneyDatabaseFromBackup(newTestContext(), archive)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(large, extracted))
}
