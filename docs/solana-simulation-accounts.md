# Solana simulation with account balances

`InquireChain(ctx, "simulateTransactionWithAccounts", params)` simulates a transaction and returns post-simulation SOL balances for explicitly requested addresses. The existing `simulateTransaction` instruction is unchanged.

## Input

`params` is a JSON object:

```json
{
  "transaction": "0x<serialized transaction hex>",
  "addresses": ["11111111111111111111111111111111"]
}
```

`transaction` is nonempty hexadecimal, with or without a lowercase `0x` prefix, matching the existing simulation instruction. `addresses` is a nonempty list of base58-encoded 32-byte public keys. The output preserves address order and duplicates. Invalid JSON, unknown input fields, invalid hex, and invalid addresses are rejected before any RPC request.

The handler sends one `simulateTransaction` RPC request with the transaction converted to base64, `sigVerify: false`, `replaceRecentBlockhash: true`, `commitment: "confirmed"`, and `accounts: {"encoding":"base64","addresses":[...]}`. It does not sign or broadcast the transaction, change the fee payer, or fetch pre-simulation balances.

## Output

```json
{
  "success": true,
  "simulation": {
    "context": {"slot": 123},
    "value": {
      "err": null,
      "logs": [],
      "accounts": [{"lamports": 123456789}],
      "unitsConsumed": 1000
    }
  },
  "balances": [
    {"address": "11111111111111111111111111111111", "lamports": "123456789"}
  ]
}
```

`simulation` retains the original RPC `result`, including context, logs, execution error, account state, and additional node fields. Its numeric fields remain JSON numbers; consumers parsing those fields must preserve integer precision. The convenient `balances[].lamports` field is a decimal string in lamports, without conversion through floating point. An actual zero balance is `"0"`.

When the node returns a null account, that address has `"lamports": null`. This is not a known zero balance and must not pass a balance-protection check. A non-null account missing its lamports, a mismatched account count on success, or a malformed simulation response returns a Go error.

An execution failure returns valid output with `success: false`, the original error and logs under `simulation.value`, and `balances: null`. This preserves diagnostics without providing balances from a failed simulation. RPC-level failures, HTTP failures, and malformed responses return a Go error. HTTP error types are preserved through wrapping.

## Fee-payer route checks

A caller must reject or retry the route when the Go error is non-nil, `success` is false, or any required account balance is null. Only then compare the known user's post-simulation lamports with the pre-simulation balance using integer arithmetic. Reject a route when that balance decreased.

A separately fetched pre-simulation balance and a simulation may use different bank states, even with the same commitment. `simulation.context.slot` is retained for the caller to track this; the handler does not guarantee a common snapshot. Do not attribute every difference between unrelated snapshots to the simulated transaction. If the node supplies pre/post balance fields in the simulation, those fields are also retained in the original result.

See the [official simulateTransaction reference](https://solana.com/developers/docs/rpc/http/simulatetransaction) for the RPC account-return contract.
