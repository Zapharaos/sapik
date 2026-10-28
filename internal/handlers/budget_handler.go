package handlers

import (
	"net/http"
	"sort"

	"github.com/Zapharaos/sapik-backend/internal/activity"
	"github.com/Zapharaos/sapik-backend/internal/budget"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/google/uuid"
)

// GetBudget handles GET /api/v1/trips/{tripID}/budget
//
// The group's budget against the shared spending, and the asking
// participant's own against what they consumed (their share of the shared
// expenses, and their personal ones), in the trip currency.
//
//	@Summary	Budgets of a trip and what was spent
//	@Tags		budget
//	@Produce	json
//	@Param		tripID	path		string	true	"Trip ID"
//	@Success	200		{object}	budget.Report
//	@Router		/api/v1/trips/{tripID}/budget [get]
func (h *Handler) GetBudget(w http.ResponseWriter, r *http.Request) {
	h.renderBudget(w, r)
}

// SetGroupBudget handles PUT /api/v1/trips/{tripID}/budget/group
//
//	@Summary	Set the group's budget (owner only): a total and amounts per category
//	@Tags		budget
//	@Accept		json
//	@Produce	json
//	@Param		tripID	path		string			true	"Trip ID"
//	@Param		budget	body		budget.Input	true	"Budget"
//	@Success	200		{object}	budget.Report
//	@Router		/api/v1/trips/{tripID}/budget/group [put]
func (h *Handler) SetGroupBudget(w http.ResponseWriter, r *http.Request) {
	h.setBudget(w, r, uuid.Nil)
}

// SetMyBudget handles PUT /api/v1/trips/{tripID}/budget/mine
//
// Seen by the participant only.
//
//	@Summary	Set my own budget in a trip: a total and amounts per category
//	@Tags		budget
//	@Accept		json
//	@Produce	json
//	@Param		tripID	path		string			true	"Trip ID"
//	@Param		budget	body		budget.Input	true	"Budget"
//	@Success	200		{object}	budget.Report
//	@Router		/api/v1/trips/{tripID}/budget/mine [put]
func (h *Handler) SetMyBudget(w http.ResponseWriter, r *http.Request) {
	me := accessFrom(r).Me
	if me == uuid.Nil {
		render.Forbidden(w, r)
		return
	}
	h.setBudget(w, r, me)
}

func (h *Handler) setBudget(w http.ResponseWriter, r *http.Request, participant uuid.UUID) {
	var in budget.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	t := tripFrom(r)
	before, after, err := h.budgets.Set(r.Context(), t, participant, in)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	// The group's budget is in the history; a participant's own stays private.
	if participant == uuid.Nil {
		from, to := budget.Describe(t, before), budget.Describe(t, after)
		keys := map[string]bool{}
		for k := range from {
			keys[k] = true
		}
		for k := range to {
			keys[k] = true
		}
		names := make([]string, 0, len(keys))
		for k := range keys {
			names = append(names, k)
		}
		sort.Strings(names)
		changes := []activity.Change{}
		for _, k := range names {
			if from[k] != to[k] {
				field := "budget"
				if k != "" {
					field = "budget:" + k
				}
				changes = append(changes, activity.Change{Field: field, From: from[k], To: to[k]})
			}
		}
		if len(changes) > 0 {
			h.record(r, t, activity.Entry{Action: activity.BudgetUpdated, Subject: t.Name, Changes: changes})
		}
	}
	h.renderBudget(w, r)
}

func (h *Handler) renderBudget(w http.ResponseWriter, r *http.Request) {
	t := tripFrom(r)
	// Only totals come out: every expense counts, each scope picks its own.
	list, err := h.expenses.List(r.Context(), t.ID, expense.Visibility{All: true})
	if err != nil {
		render.Error(w, r, err, "List expenses")
		return
	}
	report, err := h.budgets.Report(r.Context(), t, list, accessFrom(r).Me)
	if err != nil {
		render.Error(w, r, err, "Budget report")
		return
	}
	render.JSON(w, r, report)
}
