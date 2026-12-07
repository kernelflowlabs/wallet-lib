package solana

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/kernelflowlabs/wallet-lib/common/httpc"
)

func TestSimulateTransactionWithAccounts(t *testing.T) {
	addresses := []string{"11111111111111111111111111111111", "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA", "11111111111111111111111111111111"}
	for _, tx := range []string{"0001feff", "0x0001feff"} {
		for _, tc := range []struct {
			name, value string
			success     bool
			balances    []interface{}
		}{
			{"balances", `{"err":null,"accounts":[{"lamports":18446744073709551615},{"lamports":0},null],"logs":["ok"],"unitsConsumed":123,"futureField":9007199254740993}`, true, []interface{}{"18446744073709551615", "0", nil}},
			{"instruction failure", `{"err":{"InstructionError":[0,"InsufficientFunds"]},"accounts":null,"logs":["failed"]}`, false, nil},
			{"early failure", `{"err":"BlockhashNotFound","accounts":null,"logs":null}`, false, nil},
			{"failure discards balances", `{"err":"AccountNotFound","accounts":[{"lamports":9},{"lamports":8},{"lamports":7}]}`, false, nil},
		} {
			t.Run(tx+tc.name, func(t *testing.T) {
				simulation := `{"context":{"slot":9007199254740993},"value":` + tc.value + `}`
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var req struct {
						Method string
						Params []json.RawMessage
					}
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						t.Error(err)
					}
					if req.Method != "simulateTransaction" || len(req.Params) != 2 {
						t.Errorf("request=%+v", req)
						return
					}
					if string(req.Params[0]) != `"AAH+/w=="` {
						t.Errorf("transaction=%s", req.Params[0])
					}
					var config map[string]interface{}
					if err := json.Unmarshal(req.Params[1], &config); err != nil {
						t.Error(err)
					}
					want := map[string]interface{}{"encoding": "base64", "sigVerify": false, "replaceRecentBlockhash": true, "commitment": "confirmed", "accounts": map[string]interface{}{"encoding": "base64", "addresses": []interface{}{addresses[0], addresses[1], addresses[2]}}}
					if !reflect.DeepEqual(config, want) {
						t.Errorf("config=%+v", config)
					}
					w.Write([]byte(`{"jsonrpc":"2.0","id":0,"result":` + simulation + `}`))
				}))
				defer srv.Close()
				h, err := NewHandler(srv.URL, "")
				if err != nil {
					t.Fatal(err)
				}
				input, _ := json.Marshal(map[string]interface{}{"transaction": tx, "addresses": addresses})
				got, err := h.InquireChain(context.Background(), "simulateTransactionWithAccounts", string(input))
				if err != nil {
					t.Fatal(err)
				}
				var out struct {
					Success    bool
					Simulation json.RawMessage
					Balances   []struct {
						Address  string
						Lamports *string
					}
				}
				if err := json.Unmarshal([]byte(got), &out); err != nil {
					t.Fatal(err)
				}
				if out.Success != tc.success || string(out.Simulation) != simulation {
					t.Fatalf("simulation changed: %s", got)
				}
				if !tc.success {
					if out.Balances != nil {
						t.Fatalf("failed simulation returned balances: %s", got)
					}
					return
				}
				if len(out.Balances) != len(addresses) {
					t.Fatalf("wrong balance count: %s", got)
				}
				for i, b := range out.Balances {
					if b.Address != addresses[i] {
						t.Errorf("address[%d]=%s", i, b.Address)
					}
					if tc.balances[i] == nil {
						if b.Lamports != nil {
							t.Error("null account converted to balance")
						}
					} else if b.Lamports == nil || *b.Lamports != tc.balances[i].(string) {
						t.Errorf("wrong lamports at %d: %s", i, got)
					}
				}
			})
		}
	}
}

func TestSimulateTransactionWithAccountsInvalidParams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("invalid input reached RPC") }))
	defer srv.Close()
	h, err := NewHandler(srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		`{`, `null`, `[]`, `{}`,
		`{"transaction":"00","addresses":[]}`,
		`{"transaction":"00","addresses":["bad"]}`,
		`{"transaction":"00","addresses":["0xeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"]}`,
		`{"transaction":"00","addresses":"11111111111111111111111111111111"}`,
		`{"transaction":"","addresses":["11111111111111111111111111111111"]}`,
		`{"transaction":"0x","addresses":["11111111111111111111111111111111"]}`,
		`{"transaction":"xyz","addresses":["11111111111111111111111111111111"]}`,
		`{"transaction":"abc","addresses":["11111111111111111111111111111111"]}`,
		`{"transaction":"00","addresses":["11111111111111111111111111111111"],"extra":true}`,
		`{"transaction":"00","addresses":["11111111111111111111111111111111"]}{}`,
	} {
		if _, err := h.InquireChain(context.Background(), "simulateTransactionWithAccounts", input); err == nil || !strings.Contains(err.Error(), "invalid params") {
			t.Errorf("input=%s err=%v", input, err)
		}
	}
}

func TestSimulateTransactionWithAccountsResponseErrors(t *testing.T) {
	for _, result := range []string{
		`null`, `{}`, `{"context":{"slot":1}}`,
		`{"context":{"slot":1},"value":null}`,
		`{"context":{},"value":{"err":null,"accounts":[{"lamports":1}]}}`,
		`{"context":{"slot":1},"value":{"accounts":[{"lamports":1}]}}`,
		`{"context":{"slot":1},"value":{"err":null,"accounts":null}}`,
		`{"context":{"slot":1},"value":{"err":null,"accounts":[]}}`,
		`{"context":{"slot":1},"value":{"err":null,"accounts":[null,null]}}`,
		`{"context":{"slot":1},"value":{"err":null,"accounts":[{}]}}`,
		`{"context":{"slot":1},"value":{"err":null,"accounts":[{"lamports":null}]}}`,
		`{"context":{"slot":1},"value":{"err":null,"accounts":[{"lamports":-1}]}}`,
		`{"context":{"slot":1},"value":{"err":null,"accounts":[{"lamports":18446744073709551616}]}}`,
		`{"context":{"slot":1},"value":{"err":null,"accounts":[{"lamports":1.5}]}}`,
	} {
		t.Run(result, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(`{"jsonrpc":"2.0","id":0,"result":` + result + `}`))
			}))
			defer srv.Close()
			h, err := NewHandler(srv.URL, "")
			if err != nil {
				t.Fatal(err)
			}
			got, err := h.InquireChain(context.Background(), "simulateTransactionWithAccounts", `{"transaction":"00","addresses":["11111111111111111111111111111111"]}`)
			if err == nil || got != "" {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
	for _, tc := range []struct {
		status int
		body   string
	}{
		{429, `{}`},
		{200, `{"jsonrpc":"2.0","id":0,"error":{"code":-32602,"message":"invalid transaction"}}`},
		{200, `{`},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); w.Write([]byte(tc.body)) }))
		h, err := NewHandler(srv.URL, "")
		if err != nil {
			t.Fatal(err)
		}
		_, err = h.InquireChain(context.Background(), "simulateTransactionWithAccounts", `{"transaction":"00","addresses":["11111111111111111111111111111111"]}`)
		srv.Close()
		if err == nil {
			t.Fatal("expected RPC or transport error")
		}
		if tc.status == 429 {
			var status *httpc.HTTPStatusError
			if !errors.As(err, &status) || status.StatusCode != 429 {
				t.Fatalf("HTTP status lost: %v", err)
			}
		}
	}
}
