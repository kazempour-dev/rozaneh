package model

// Plan is a set of limits that an administrator gives to new users again and again.
type Plan struct {
	ID string `json:"id" maxLength:"40"`
	// Name may be empty. The panel then describes the plan by its limits.
	Name    string `json:"name" maxLength:"160"`
	Bundle  string `json:"bundle" maxLength:"40"`
	Quota   int64  `json:"quota"`
	Period  Period `json:"period" enum:"once,daily,weekly,monthly"`
	Devices int    `json:"devices"`
	// Days is zero for a plan without an end.
	Days int `json:"days"`
	// Later lets the days begin with the first connection.
	Later bool `json:"later"`
}

// Validate checks everything that an administrator can set.
func (p Plan) Validate() error {
	if !OneLine(p.Name, MaxNickname) {
		return ErrNickname
	}
	return User{Nickname: "1", QuotaBytes: p.Quota, Period: p.Period, Devices: p.Devices, Lasts: p.Days}.Validate()
}

// UsualPlans are in the list until the administrator changes it.
func UsualPlans() []Plan {
	const gigabyte = int64(1) << 30
	return []Plan{
		{ID: "month-50", Bundle: "everyday", Quota: 50 * gigabyte, Period: Once, Devices: 2, Days: 30, Later: true},
		{ID: "month", Bundle: "everyday", Period: Once, Devices: 3, Days: 30, Later: true},
		{ID: "season-150", Bundle: "everyday", Quota: 150 * gigabyte, Period: Once, Devices: 3, Days: 90, Later: true},
	}
}
