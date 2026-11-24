package export

import (
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/rates"
)

// Labels holds the texts of an export in one language.
type Labels struct {
	ExpensesSheet, BalancesSheet, SettlementsSheet string

	Date, Time, Title, Brand, Type, PaidBy, PaymentMethod, Categories, Tags string
	Paid, Amount, Currency, SecondCurrency, Rate, RateSource                string
	Split, Personal, Notes, Participant, Share, Balance, From, To           string
	Attachments                                                             string
	Yes                                                                     string

	CurrenciesLabel, PeriodLabel, ExportedLabel string

	inTripCurrency, sharesIn string
	types, splits, payments  map[string]string
	rateSources              map[rates.Source]string

	dateLayout, dateTimeLayout string
	// CSVSeparator is ";" in French so that Excel opens the file in columns.
	CSVSeparator string
}

// LabelsFor returns the labels of a language ("fr" or "en", French by default).
func LabelsFor(lang string) Labels {
	if strings.HasPrefix(strings.ToLower(lang), "en") {
		return english
	}
	return french
}

func (l Labels) InTripCurrency(currency string) string {
	return strings.ReplaceAll(l.inTripCurrency, "{c}", currency)
}
func (l Labels) SharesIn(currency string) string {
	return strings.ReplaceAll(l.sharesIn, "{c}", currency)
}
func (l Labels) ExpenseType(t expense.Type) string    { return l.types[string(t)] }
func (l Labels) SplitMode(m expense.SplitMode) string { return l.splits[string(m)] }

func (l Labels) PaymentMethodName(m expense.PaymentMethod) string {
	return l.payments[string(m)]
}

func (l Labels) RateSourceName(source rates.Source, date string) string {
	name := l.rateSources[source]
	if date != "" && source != rates.SourceManual {
		name += " (" + date + ")"
	}
	return name
}

// FormatDate formats a stored date ("2026-10-18" or RFC 3339) as a day.
func (l Labels) FormatDate(value string) string {
	if len(value) < 10 {
		return value
	}
	day, err := time.Parse(time.DateOnly, value[:10])
	if err != nil {
		return value
	}
	return day.Format(l.dateLayout)
}

func (l Labels) FormatDateTime(t time.Time) string {
	return t.Format(l.dateTimeLayout)
}

var french = Labels{
	ExpensesSheet: "Dépenses", BalancesSheet: "Équilibres", SettlementsSheet: "Remboursements",
	Date: "Date", Time: "Heure", Title: "Titre", Brand: "Marque", Type: "Type", PaidBy: "Payé par",
	PaymentMethod: "Moyen de paiement", Categories: "Catégorie", Tags: "Tags",
	Paid: "Payé", Amount: "Montant", Currency: "Devise", SecondCurrency: "Deuxième devise", Rate: "Taux",
	RateSource: "Source du taux", Split: "Répartition", Attachments: "Pièces jointes", Personal: "Perso", Notes: "Notes",
	Participant: "Participant", Share: "Sa part", Balance: "Solde", From: "De", To: "À", Yes: "oui",
	CurrenciesLabel: "Devises", PeriodLabel: "Dates", ExportedLabel: "Exporté le",
	inTripCurrency: "Montant ({c})", sharesIn: "Part de chacun ({c})",
	types:  map[string]string{"expense": "Dépense", "transfer": "Remboursement"},
	splits: map[string]string{"equal": "Égale", "shares": "Parts", "percent": "Pourcentages", "amounts": "Montants"},
	payments: map[string]string{"card": "Carte", "cash": "Espèces", "apple_pay": "Apple Pay", "google_pay": "Google Pay",
		"mobile_app": "Appli", "bank_transfer": "Virement", "other": "Autre"},
	rateSources: map[rates.Source]string{rates.SourceLive: "en direct", rates.SourceHourly: "de l'heure",
		rates.SourceDaily: "du jour", rates.SourceManual: "saisi", rates.SourceIdentity: ""},
	dateLayout: "02/01/2006", dateTimeLayout: "02/01/2006 15:04", CSVSeparator: ";",
}

var english = Labels{
	ExpensesSheet: "Expenses", BalancesSheet: "Balances", SettlementsSheet: "Reimbursements",
	Date: "Date", Time: "Time", Title: "Title", Brand: "Brand", Type: "Type", PaidBy: "Paid by",
	PaymentMethod: "Payment method", Categories: "Category", Tags: "Tags",
	Paid: "Paid", Amount: "Amount", Currency: "Currency", SecondCurrency: "Second currency", Rate: "Rate",
	RateSource: "Rate source", Split: "Split", Attachments: "Attachments", Personal: "Personal", Notes: "Notes",
	Participant: "Participant", Share: "Share", Balance: "Balance", From: "From", To: "To", Yes: "yes",
	CurrenciesLabel: "Currencies", PeriodLabel: "Dates", ExportedLabel: "Exported on",
	inTripCurrency: "Amount ({c})", sharesIn: "Each one's share ({c})",
	types:  map[string]string{"expense": "Expense", "transfer": "Reimbursement"},
	splits: map[string]string{"equal": "Equal", "shares": "Shares", "percent": "Percentages", "amounts": "Amounts"},
	payments: map[string]string{"card": "Card", "cash": "Cash", "apple_pay": "Apple Pay", "google_pay": "Google Pay",
		"mobile_app": "App", "bank_transfer": "Bank transfer", "other": "Other"},
	rateSources: map[rates.Source]string{rates.SourceLive: "live", rates.SourceHourly: "hourly",
		rates.SourceDaily: "daily", rates.SourceManual: "typed", rates.SourceIdentity: ""},
	dateLayout: "2006-01-02", dateTimeLayout: "2006-01-02 15:04", CSVSeparator: ",",
}
