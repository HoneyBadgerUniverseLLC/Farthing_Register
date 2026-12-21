// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package provenance

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/James-HoneyBadger/hb-sunrise/pkg/converters/msmoney"
)

func TestManifestExportHashAndPreservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.csv")
	content := []byte("date,amount\n2024-03-05,-12.3456\n")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	data := &msmoney.ExtractedData{
		Transactions: []msmoney.ExtractedTransaction{
			{SourceHandle: 42, SourceAmount: -123456, Type: msmoney.ExtractedTypeExpense},
		},
	}
	if err := Write(path, "synthetic-source", "test", data); err != nil {
		t.Fatal(err)
	}
	manifest := path + ".manifest.json"
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		SourceHash string   `json:"sourceSha256"`
		ExportHash string   `json:"exportSha256"`
		ExportFile string   `json:"exportFile"`
		Records    []record `json:"extractedRecords"`
	}
	if err := json.Unmarshal(before, &doc); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	if doc.SourceHash != "synthetic-source" || doc.ExportHash != hex.EncodeToString(sum[:]) || doc.ExportFile != "ledger.csv" {
		t.Fatalf("unexpected manifest: %+v", doc)
	}
	if len(doc.Records) != 1 || doc.Records[0].Index != 1 || doc.Records[0].Handle != "42" || doc.Records[0].Original != "-123456" {
		t.Fatalf("original record not preserved: %+v", doc.Records)
	}
	data.Transactions[0].SourceAmount = 123456
	if err := Write(path, "different-source", "test", data); err == nil {
		t.Fatal("existing sidecar was overwritten")
	}
	after, err := os.ReadFile(manifest)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("original sidecar changed: %v", err)
	}
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(content, actual) {
		t.Fatalf("original export changed: %v", err)
	}
}

func TestManifestFilteredScope(t *testing.T) {
	data := &msmoney.ExtractedData{
		Accounts: []msmoney.ExtractedAccount{{Name: "Unused", Currency: "USD"}},
	}
	for _, filtered := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "ledger.csv")
		if err := os.WriteFile(path, []byte("date,amount\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := WriteScoped(path, "synthetic-source", "test", data, filtered); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(path + ".manifest.json")
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Filtered *bool          `json:"filteredExport"`
			Findings map[string]int `json:"findingCounts"`
		}
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Filtered == nil || *doc.Filtered != filtered || doc.Findings == nil {
			t.Fatalf("missing or incorrect scope fields: %+v", doc)
		}
		if filtered && len(doc.Findings) != 0 {
			t.Fatalf("filtered export contains whole-dataset findings: %+v", doc.Findings)
		}
		if !filtered && (len(doc.Findings) != 1 || doc.Findings[string(msmoney.FindingAccountWithoutTransactions)] != 1) {
			t.Fatalf("whole-dataset validation finding missing: %+v", doc.Findings)
		}
	}
}
