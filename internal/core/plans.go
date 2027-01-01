package core

import (
	"context"
	"errors"
	"slices"

	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

const maxPlans = 30

// ErrPlans is returned for more plans than anybody can choose from.
var ErrPlans = errors.New("there can be at most 30 plans")

// SavePlans replaces the list of plans. Users keep the limits that they have.
func (c *Core) SavePlans(ctx context.Context, plans []model.Plan) error {
	if len(plans) > maxPlans {
		return ErrPlans
	}
	plans = append([]model.Plan{}, plans...)
	for i := range plans {
		if err := errors.Join(plans[i].Validate(), c.checkBundle(ctx, plans[i].Bundle)); err != nil {
			return err
		}
		repeated := slices.ContainsFunc(plans[:i], func(p model.Plan) bool { return p.ID == plans[i].ID })
		if plans[i].ID == "" || repeated {
			plans[i].ID = secret.Word(8)
		}
	}
	return c.change(ctx, func(s *State) error { s.Plans = plans; return nil })
}

// FromPlan returns the limits of a plan for a new user.
func (c *Core) FromPlan(p model.Plan, nickname string) UserInput {
	in := UserInput{Nickname: nickname, BundleID: p.Bundle, Quota: p.Quota, Period: p.Period, Devices: p.Devices}
	switch {
	case p.Later:
		in.Lasts = p.Days
	case p.Days > 0:
		in.Expires = c.now().UTC().AddDate(0, 0, p.Days)
	}
	return in
}
