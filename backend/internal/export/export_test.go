package export

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/rates"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

func sampleTrip() Trip {
	alice, bob := uuid.New(), uuid.New()
	food := uuid.New()
	tr := trip.Trip{
		ID: uuid.New(), Name: "Corée 2026", Emoji: "🇰🇷", Currency: "EUR", AltCurrency: "KRW",
		StartDate: "2026-10-01", EndDate: "2026-10-15",
		Participants: []trip.Participant{{ID: alice, Name: "Alice"}, {ID: bob, Name: "Bob"}},
		Categories:   []trip.Category{{ID: food, Name: "Restaurant"}},
	}
	// The repository lists expenses most recent first.
	expenses := []expense.Expense{
		{Type: expense.TypeExpense, Title: "Bibimbap", Brand: "olive-young", Date: "2026-10-03T20:15:00+09:00", PaidBy: bob,
			PaymentMethod: expense.PaymentCash, Currency: "KRW", Amount: 30000, AltCurrency: "EUR", AltAmount: 20.4,
			Rate: 0.00068, RateSource: rates.SourceDaily, RateDate: "2026-10-02", BaseAmount: 20.4, SplitMode: expense.SplitEqual,
			Shares:      []expense.Share{{ParticipantID: alice, Value: 1, Owed: 15000}, {ParticipantID: bob, Value: 1, Owed: 15000}},
			CategoryIDs: []uuid.UUID{food}},
		{Type: expense.TypeExpense, Title: "Hôtel", Date: "2026-10-02", PaidBy: alice, Currency: "EUR", Amount: 2.47,
			BaseAmount: 2.47, SplitMode: expense.SplitEqual,
			Shares: []expense.Share{{ParticipantID: alice, Value: 1, Owed: 1.235}, {ParticipantID: bob, Value: 1, Owed: 1.235}}},
	}
	return Trip{
		Trip:       tr,
		Expenses:   expenses,
		Balances:   expense.ComputeBalances([]uuid.UUID{alice, bob}, expenses, "EUR"),
		BrandName:  func(key string) string { return map[string]string{"olive-young": "Olive Young"}[key] },
		ExportedAt: time.Date(2026, 10, 25, 21, 30, 0, 0, time.UTC),
	}
}

func TestWriteXLSX(t *testing.T) {
	result, err := Write(sampleTrip(), FormatXLSX, LabelsFor("fr"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = result.RemoveFile() }()

	f, err := excelize.OpenFile(result.Filepath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if sheets := f.GetSheetList(); len(sheets) != 3 || sheets[0] != "Dépenses" || sheets[1] != "Équilibres" || sheets[2] != "Remboursements" {
		t.Fatalf("unexpected sheets %v", sheets)
	}

	rows, err := f.GetRows("Dépenses")
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, r := range rows {
		all += strings.Join(r, "|") + "\n"
	}
	for _, want := range []string{"Corée 2026", "Payé par", "Part de chacun (EUR)", "Alice", "Bob", "Hôtel", "Bibimbap",
		"Olive Young", "Espèces", "Restaurant", "02/10/2026", "20:15", "KRW", "du jour (2026-10-02)"} {
		if !strings.Contains(all, want) {
			t.Fatalf("expenses sheet misses %q:\n%s", want, all)
		}
	}
	// Oldest first: the hotel (2 Oct) comes before the bibimbap (3 Oct).
	if strings.Index(all, "Hôtel") > strings.Index(all, "Bibimbap") {
		t.Fatal("expenses should be listed oldest first")
	}

	balances, _ := f.GetRows("Équilibres")
	if len(balances) != 3 || balances[0][0] != "Participant" {
		t.Fatalf("unexpected balances sheet %v", balances)
	}
	settlements, _ := f.GetRows("Remboursements")
	if len(settlements) != 2 || settlements[1][0] != "Alice" || settlements[1][1] != "Bob" {
		t.Fatalf("unexpected settlements sheet %v", settlements)
	}
}

func TestWriteCSV(t *testing.T) {
	result, err := Write(sampleTrip(), FormatCSV, LabelsFor("en"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = result.RemoveFile() }()

	content, err := os.ReadFile(result.Filepath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	if !strings.Contains(text, "Paid by") || !strings.Contains(text, "Bibimbap") || !strings.Contains(text, "2026-10-02") {
		t.Fatalf("unexpected CSV:\n%s", text)
	}
	// Every row has as many cells as the header, even with empty values
	// (the hotel has no second currency nor brand).
	lines := strings.Split(strings.TrimSpace(text), "\n")
	width := strings.Count(lines[0], ",")
	for i, line := range lines {
		if strings.Count(line, ",") != width {
			t.Fatalf("line %d has %d separators, want %d: %q", i, strings.Count(line, ","), width, line)
		}
	}
	if strings.Contains(text, "Corée 2026") {
		t.Fatal("the CSV holds the expenses only, without the trip preamble")
	}
	if !strings.Contains(LabelsFor("fr").CSVSeparator, ";") {
		t.Fatal("French CSV files use ; so that Excel opens them in columns")
	}
}

// Texts typed by a participant never run as formulas in a spreadsheet.
func TestCSVHasNoFormula(t *testing.T) {
	tr := sampleTrip()
	tr.Expenses[0].Title = `=HYPERLINK("https://evil.example")`
	tr.Expenses[0].Notes = "@SUM(1)"
	tr.Trip.Participants[0].Name = "+Alice"
	tr.Trip.Categories[0].Name = "-Food"
	result, err := Write(tr, FormatCSV, LabelsFor("en"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = result.RemoveFile() }()
	content, err := os.ReadFile(result.Filepath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`'=HYPERLINK`, "'@SUM", "'+Alice", "'-Food"} {
		if !strings.Contains(string(content), want) {
			t.Errorf("%s is missing:\n%s", want, content)
		}
	}
	if tr.Trip.Participants[0].Name != "+Alice" {
		t.Error("the trip itself was changed")
	}
}
