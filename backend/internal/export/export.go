// Package export turns a trip into go-spit tables: the expenses, the balances
// and the reimbursements, for an Excel workbook or a CSV file.
package export

import (
	"slices"
	"strings"
	"time"

	"github.com/Zapharaos/go-spit"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

// Format is a supported export format.
type Format string

const (
	FormatXLSX Format = "xlsx"
	FormatCSV  Format = "csv"
)

// Trip gathers what an export needs.
type Trip struct {
	Trip     trip.Trip
	Expenses []expense.Expense
	Balances expense.Balances
	// BrandName returns the display name of a brand key ("" when unknown).
	BrandName func(key string) string
	// ExportedAt is printed at the top of the workbook.
	ExportedAt time.Time
}

var (
	headerStyle = &spit.Style{Bold: true, TextColor: "#FFFFFF", BackgroundColor: "#C12014", Alignment: spit.AlignmentCenterMiddle}
	titleStyle  = &spit.Style{Bold: true, FontSize: 14}
	noteStyle   = &spit.Style{Italic: true, TextColor: "#57534E"}
)

// numFmt is the Excel number format of an amount in a currency.
func numFmt(currency string) string {
	if money.Decimals(currency) == 0 {
		return `#,##0 "` + currency + `"`
	}
	return `#,##0.00 "` + currency + `"`
}

// amountColumn is a numeric column displayed in a given currency.
func amountColumn(name, label, currency string) *spit.Column {
	return spit.NewColumn(name, label).WithStyle(&spit.Style{NumFmt: numFmt(currency), Alignment: spit.AlignmentRight})
}

// ExpensesTable lists the expenses, oldest first, with each participant's
// share converted to the trip currency.
func ExpensesTable(t Trip, l Labels, withPreamble bool) *spit.Table {
	tr := t.Trip
	participants := map[uuid.UUID]string{}
	for _, p := range tr.Participants {
		participants[p.ID] = p.Name
	}
	tagNames := map[uuid.UUID]string{}
	for _, tag := range tr.Tags {
		tagNames[tag.ID] = tag.Name
	}
	categories := map[uuid.UUID]string{}
	for _, c := range tr.Categories {
		categories[c.ID] = c.Name
	}

	shareColumns := spit.Columns{}
	for _, p := range tr.Participants {
		shareColumns = append(shareColumns, amountColumn("share-"+p.ID.String(), p.Name, tr.Currency))
	}

	columns := spit.Columns{
		spit.NewColumn("date", l.Date).WithWidth(12),
		spit.NewColumn("time", l.Time).WithWidth(8),
		spit.NewColumn("title", l.Title).WithWidth(30),
		spit.NewColumn("brand", l.Brand).WithWidth(16),
		spit.NewColumn("type", l.Type).WithWidth(14),
		spit.NewColumn("paidBy", l.PaidBy).WithWidth(14),
		spit.NewColumn("payment", l.PaymentMethod).WithWidth(14),
		spit.NewColumn("categories", l.Categories).WithWidth(22),
		spit.NewColumn("tags", l.Tags).WithWidth(22),
		spit.NewColumn("", l.Paid).WithSubColumns(spit.Columns{
			spit.NewColumn("amount", l.Amount).WithStyle(&spit.Style{NumFmt: "#,##0.00", Alignment: spit.AlignmentRight}),
			spit.NewColumn("currency", l.Currency).WithWidth(8),
		}),
		spit.NewColumn("", l.SecondCurrency).WithSubColumns(spit.Columns{
			spit.NewColumn("altAmount", l.Amount).WithStyle(&spit.Style{NumFmt: "#,##0.00", Alignment: spit.AlignmentRight}),
			spit.NewColumn("altCurrency", l.Currency).WithWidth(8),
			spit.NewColumn("rate", l.Rate).WithStyle(&spit.Style{NumFmt: "0.000000"}),
			spit.NewColumn("rateSource", l.RateSource).WithWidth(16),
		}),
		amountColumn("baseAmount", l.InTripCurrency(tr.Currency), tr.Currency).WithWidth(16),
		spit.NewColumn("split", l.Split).WithWidth(12),
		spit.NewColumn("", l.SharesIn(tr.Currency)).WithSubColumns(shareColumns),
		spit.NewColumn("personal", l.Personal).WithWidth(8),
		spit.NewColumn("attachments", l.Attachments).WithWidth(12),
		spit.NewColumn("notes", l.Notes).WithWidth(30),
	}

	// Oldest first reads like a logbook.
	data := make(spit.DataSlice, 0, len(t.Expenses))
	for i := len(t.Expenses) - 1; i >= 0; i-- {
		e := t.Expenses[i]
		row := spit.Data{
			"date":       l.FormatDate(e.Date),
			"time":       timeOf(e.Date),
			"title":      e.Title,
			"type":       l.ExpenseType(e.Type),
			"paidBy":     participants[e.PaidBy],
			"payment":    l.PaymentMethodName(e.PaymentMethod),
			"amount":     e.Amount,
			"currency":   e.Currency,
			"baseAmount": e.BaseAmount,
			"split":      l.SplitMode(e.SplitMode),
			"notes":      e.Notes,
		}
		if len(e.Images) > 0 {
			row["attachments"] = len(e.Images)
		}
		if e.Brand != "" && t.BrandName != nil {
			row["brand"] = t.BrandName(e.Brand)
		}
		names := []string{}
		for _, id := range e.CategoryIDs {
			if name, ok := categories[id]; ok {
				names = append(names, name)
			}
		}
		row["categories"] = strings.Join(names, ", ")
		tags := []string{}
		for _, id := range e.TagIDs {
			if name, ok := tagNames[id]; ok {
				tags = append(tags, name)
			}
		}
		row["tags"] = strings.Join(tags, ", ")
		if e.AltCurrency != "" {
			row["altAmount"] = e.AltAmount
			row["altCurrency"] = e.AltCurrency
			row["rate"] = e.Rate
			row["rateSource"] = l.RateSourceName(e.RateSource, e.RateDate)
		}
		if e.Personal {
			row["personal"] = l.Yes
		}

		sum := 0.0
		for _, s := range e.Shares {
			sum += s.Owed
		}
		if sum > 0 {
			for _, s := range e.Shares {
				row["share-"+s.ParticipantID.String()] = money.Round(s.Owed*e.BaseAmount/sum, tr.Currency)
			}
		}
		data = append(data, row)
	}

	table := spit.NewTable(data, columns, true).WithHeaderOptions(spit.NewHeaderOptions().WithStyle(headerStyle))
	if withPreamble {
		table.WithPreamble(preamble(t, l))
	}
	return table
}

// preamble describes the trip above the expenses.
func preamble(t Trip, l Labels) spit.PreambleRows {
	tr := t.Trip
	currencies := tr.Currency
	if tr.AltCurrency != "" {
		currencies += " · " + tr.AltCurrency
	}
	period := ""
	if tr.StartDate != "" {
		period = l.FormatDate(tr.StartDate)
		if tr.EndDate != "" && tr.EndDate != tr.StartDate {
			period += " → " + l.FormatDate(tr.EndDate)
		}
	}
	return spit.PreambleRows{
		spit.NewPreambleRow(strings.TrimSpace(tr.Emoji + " " + tr.Name)).WithStyle(titleStyle),
		spit.NewPreambleRow(l.CurrenciesLabel, currencies, l.PeriodLabel, period).WithStyle(noteStyle),
		spit.NewPreambleRow(l.ExportedLabel, l.FormatDateTime(t.ExportedAt)).WithStyle(noteStyle),
		spit.NewPreambleRow(),
	}
}

// BalancesTable lists what each participant paid, consumed and must receive.
func BalancesTable(t Trip, l Labels) *spit.Table {
	names := map[uuid.UUID]string{}
	for _, p := range t.Trip.Participants {
		names[p.ID] = p.Name
	}
	currency := t.Balances.Currency
	columns := spit.Columns{
		spit.NewColumn("name", l.Participant).WithWidth(18),
		amountColumn("paid", l.Paid, currency).WithWidth(16),
		amountColumn("owed", l.Share, currency).WithWidth(16),
		amountColumn("balance", l.Balance, currency).WithWidth(16),
	}
	data := spit.DataSlice{}
	for _, b := range t.Balances.Balances {
		data = append(data, spit.Data{"name": names[b.ParticipantID], "paid": b.Paid, "owed": b.Owed, "balance": b.Balance})
	}
	return spit.NewTable(data, columns, true).WithHeaderOptions(spit.NewHeaderOptions().WithStyle(headerStyle))
}

// SettlementsTable lists the reimbursements that settle the balances.
func SettlementsTable(t Trip, l Labels) *spit.Table {
	names := map[uuid.UUID]string{}
	for _, p := range t.Trip.Participants {
		names[p.ID] = p.Name
	}
	columns := spit.Columns{
		spit.NewColumn("from", l.From).WithWidth(18),
		spit.NewColumn("to", l.To).WithWidth(18),
		amountColumn("amount", l.Amount, t.Balances.Currency).WithWidth(16),
	}
	data := spit.DataSlice{}
	for _, s := range t.Balances.Settlements {
		data = append(data, spit.Data{"from": names[s.From], "to": names[s.To], "amount": s.Amount})
	}
	return spit.NewTable(data, columns, true).WithHeaderOptions(spit.NewHeaderOptions().WithStyle(headerStyle))
}

// Workbook returns the sheets of the Excel export.
func Workbook(t Trip, l Labels) []spit.Spreadsheet {
	return []spit.Spreadsheet{
		spit.NewSpreadsheetExcelize(l.ExpensesSheet, ExpensesTable(t, l, true)),
		spit.NewSpreadsheetExcelize(l.BalancesSheet, BalancesTable(t, l)),
		spit.NewSpreadsheetExcelize(l.SettlementsSheet, SettlementsTable(t, l)),
	}
}

// Write exports a trip in the given format to a temporary file.
func Write(t Trip, format Format, l Labels) (*spit.FileWriteResult, error) {
	params := spit.FileWriteParams{
		Filename:    "sapik-" + t.Trip.Name,
		UseTempFile: true,
	}
	if format == FormatCSV {
		return spit.ExportCSV(l.CSVSeparator, ExpensesTable(plainText(t), l, false), params)
	}
	return spit.ExportXLSXSheets(Workbook(t, l), params)
}

// plainText returns the trip with the texts people typed safe in a CSV file,
// where a spreadsheet would run one starting with "=" as a formula.
func plainText(t Trip) Trip {
	safe := func(s string) string {
		if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
			return "'" + s
		}
		return s
	}
	t.Trip.Participants = slices.Clone(t.Trip.Participants)
	for i := range t.Trip.Participants {
		t.Trip.Participants[i].Name = safe(t.Trip.Participants[i].Name)
	}
	t.Trip.Categories = slices.Clone(t.Trip.Categories)
	for i := range t.Trip.Categories {
		t.Trip.Categories[i].Name = safe(t.Trip.Categories[i].Name)
	}
	t.Trip.Tags = slices.Clone(t.Trip.Tags)
	for i := range t.Trip.Tags {
		t.Trip.Tags[i].Name = safe(t.Trip.Tags[i].Name)
	}
	t.Expenses = slices.Clone(t.Expenses)
	for i := range t.Expenses {
		t.Expenses[i].Title = safe(t.Expenses[i].Title)
		t.Expenses[i].Notes = safe(t.Expenses[i].Notes)
	}
	if name := t.BrandName; name != nil {
		t.BrandName = func(key string) string { return safe(name(key)) }
	}
	return t
}

// timeOf returns the local time of a stored expense date ("" for a day alone).
func timeOf(date string) string {
	if len(date) < 16 {
		return ""
	}
	return date[11:16]
}
