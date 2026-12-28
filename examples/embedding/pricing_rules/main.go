package main

import (
	"fmt"
	"log"

	"github.com/sabtain05/engo/pkg/engo"
)

type Order struct {
	ID       string  `json:"id"`
	Tier     string  `json:"tier"`
	Subtotal float64 `json:"subtotal"`
	Coupon   string  `json:"coupon"`
}

type Quote struct {
	DiscountPct float64 `json:"discount_pct"`
	FinalTotal  float64 `json:"final_total"`
	Reason      string  `json:"reason"`
}

const pricingRule = `
use "math".

create variable named discount_pct set to 0.
create variable named reason set to "standard".

check if order["tier"] equals "enterprise" and order["subtotal"] is at least 500.
    discount_pct is now 20.
    reason is now "enterprise_volume".
otherwise check if order["tier"] equals "pro".
    discount_pct is now 10.
    reason is now "pro_member".
end check.

create variable named coupon_pct set to call lookup_coupon with order["coupon"].
check if coupon_pct is greater than discount_pct.
    discount_pct is now coupon_pct.
    reason is now "coupon:" plus order["coupon"].
end check.

create variable named final_total set to call math.round_to with order["subtotal"] times (1 minus discount_pct divided by 100) and 2.
create variable named quote set to {"discount_pct": discount_pct, "final_total": final_total, "reason": reason}.
`

func main() {
	coupons := map[string]float64{
		"WELCOME15": 15,
		"VIP25":     25,
	}

	baseOpts := engo.DefaultSandboxOptions().
		WithGlobal("order", Order{}).
		WithFunc("lookup_coupon", func(args ...any) (any, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("lookup_coupon expects 1 argument")
			}
			code, _ := args[0].(string)
			return coupons[code], nil
		})

	// Compile the natural-English rule once and reuse across requests.
	prog, err := engo.Compile(pricingRule, baseOpts)
	if err != nil {
		log.Fatalf("compile failed: %v", err)
	}

	orders := []Order{
		{ID: "ord_101", Tier: "enterprise", Subtotal: 1200, Coupon: ""},
		{ID: "ord_102", Tier: "pro", Subtotal: 200, Coupon: "WELCOME15"},
		{ID: "ord_103", Tier: "free", Subtotal: 80, Coupon: "VIP25"},
	}

	for _, ord := range orders {
		res, err := prog.Run(baseOpts.WithGlobal("order", ord))
		if err != nil {
			log.Fatalf("run %s failed: %v", ord.ID, err)
		}
		var q Quote
		if err := res.Decode("quote", &q); err != nil {
			log.Fatalf("decode %s failed: %v", ord.ID, err)
		}
		fmt.Printf("%s -> total=$%.2f discount=%.0f%% (%s)\n", ord.ID, q.FinalTotal, q.DiscountPct, q.Reason)
	}
}
