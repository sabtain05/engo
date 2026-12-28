package main

import (
	"fmt"
	"log"

	"github.com/sabtain05/engo/pkg/engo"
)

type Decision struct {
	Enabled bool   `json:"enabled"`
	Variant string `json:"variant"`
}

const flagRule = `
create variable named enabled set to false.
create variable named variant set to "control".

check if user["internal"] equals true.
    enabled is now true.
    variant is now "beta".
otherwise check if user["plan"] equals "enterprise" and user["bucket"] is less than 50.
    enabled is now true.
    variant is now "enterprise_fast".
otherwise check if user["bucket"] is less than 10.
    enabled is now true.
    variant is now "rollout_10".
end check.

create variable named decision set to {"enabled": enabled, "variant": variant}.
`

func main() {
	baseOpts := engo.DefaultSandboxOptions().WithGlobal("user", map[string]any{})
	prog, err := engo.Compile(flagRule, baseOpts)
	if err != nil {
		log.Fatalf("compile failed: %v", err)
	}

	payloads := []string{
		`{"id":"u1","internal":true,"plan":"free","bucket":99}`,
		`{"id":"u2","internal":false,"plan":"enterprise","bucket":25}`,
		`{"id":"u3","internal":false,"plan":"free","bucket":75}`,
	}

	for _, raw := range payloads {
		runOpts, err := baseOpts.WithJSON("user", []byte(raw))
		if err != nil {
			log.Fatalf("invalid json: %v", err)
		}
		res, err := prog.Run(runOpts)
		if err != nil {
			log.Fatalf("run failed: %v", err)
		}
		var d Decision
		if err := res.Decode("decision", &d); err != nil {
			log.Fatalf("decode failed: %v", err)
		}
		fmt.Printf("%s -> enabled=%v variant=%s\n", raw, d.Enabled, d.Variant)
	}
}
