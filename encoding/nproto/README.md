# Numeric for Protocol Buffers

Use `github.com/nehemming/numeric/encoding/nproto` to send [N128, N192, N256, N384, N512 and the four integer types](../../README.md#choosing-a-type) in a protobuf message. This is a separate Go module so applications using only Numeric's core types need no protobuf dependency.

To try the examples from a checkout, run the following command from the repository root. The [module file](go.mod) points to the local Numeric source.

```sh
(cd encoding/nproto && go test -run '^Example' ./...)
```

N384 and N512 have their own messages, `numeric.v1.N384` and `numeric.v1.N512`, with the same helpers as the narrower types: `NewN384` and `AsN384`, `NewN512` and `AsN512`, and the Decimal conversions. They are not widenings of N256, and a reader must reject any length other than 48 or 64 bytes. Use them when a value needs the precision the wider type keeps.

Choose the representation that matches your readers.

| Format | Use it when | Decimal status |
|---|---|---|
| [`numeric.v1` binary messages](proto/numeric/v1/numeric.proto) | Both sides understand Numeric's fixed-width encoding | Preserves truncation, approximation, overflow and NaN at the same width |
| `google.type.Decimal` | Clients need standard decimal text | Requires an exact, finite value |

## Binary messages

Import the [schema](proto/numeric/v1/numeric.proto) in your `.proto` file.

```proto
syntax = "proto3";

import "numeric/v1/numeric.proto";

message Level {
  numeric.v1.N128 price = 1;
  numeric.v1.U256 quantity = 2;
}
```

Set the generated `Level.Price` field with `nproto.NewN128(price)` and read it with `level.GetPrice().AsN128()`. You can also use the message on its own.

```go
package main

import (
    "fmt"

    "github.com/nehemming/numeric/encoding/nproto"
    "github.com/nehemming/numeric/n128"
)

func main() {
    msg := nproto.NewN128(n128.MustFromString("101.25"))
    price, err := msg.AsN128()
    if err != nil {
        fmt.Println(err)
        return
    }
    fmt.Println(price, price.IsExact()) // 101.25 true
}
```

Each message stores the output of `AppendBinary` in a `bytes` field. The sizes below exclude protobuf field tags and length prefixes.

| Message | Go type | Payload | Write | Read |
|---|---|---:|---|---|
| `numeric.v1.N128` | `n128.Numeric` | 16 bytes | `NewN128` | `AsN128` |
| `numeric.v1.N192` | `n192.Numeric` | 24 bytes | `NewN192` | `AsN192` |
| `numeric.v1.N256` | `n256.Numeric` | 32 bytes | `NewN256` | `AsN256` |
| `numeric.v1.I128` | `i128.Int` | 16 bytes | `NewI128` | `AsI128` |
| `numeric.v1.U128` | `u128.UInt` | 16 bytes | `NewU128` | `AsU128` |
| `numeric.v1.I256` | `i256.Int` | 32 bytes | `NewI256` | `AsI256` |
| `numeric.v1.U256` | `u256.UInt` | 32 bytes | `NewU256` | `AsU256` |
| `numeric.v1.N384` | `n384.Numeric` | 48 bytes | `NewN384` | `AsN384` |
| `numeric.v1.N512` | `n512.Numeric` | 64 bytes | `NewN512` | `AsN512` |

- A nil message or empty payload reads as zero. Check for `nil` first if the field's presence matters.
- A successful decode can return a marked decimal. Check `IsExact()` if the application requires an ordinary number.
- `Set` reuses the message's byte slice when it has enough capacity. See the [examples](examples_test.go) for a complete wire round trip and buffer reuse.

### Changing widths

Decimal readers accept payloads of the three narrower decimal widths. Narrowing can mark truncation or overflow without returning an error. An overflow from N128 or N192 becomes NaN when widened to N256. [Widening a truncated N128](../../README.md#conversions) keeps the digits and changes the mark from `~` to `~~`.

Integer readers accept either integer width with the same signedness. Narrowing a value that does not fit returns an error wrapping `numeric.ErrIntegerOutOfRange`. The payload does not identify signedness, so both sides must agree on it.

## google.type.Decimal

Use `NewDecimalN128` and `FromDecimalN128` for N128, replacing the suffix with the desired type. The default `numeric.Numeric` uses `NewDecimalN256` and `FromDecimalN256`.

```go
price := n128.MustFromString("101.25")
msg, err := nproto.NewDecimalN128(price)
if err != nil {
    return err
}
fmt.Println(msg.GetValue()) // 101.25
```

- Writing a marked decimal, overflow or NaN returns an error wrapping `numeric.ErrNotExact`. Reading a nonempty decimal uses the target type's strict `Parse`, including support for exponents.
- Writing an integer, for example with `NewDecimalU256`, returns a message directly. Integer readers require base-10 integer text in range. They reject a decimal point or exponent even if the mathematical value is integral.
- A nil message or an empty `value` string reads as zero for every type.

## Development

Run `go test ./...` in this directory. After editing the [schema](proto/numeric/v1/numeric.proto), run `go generate ./...` here with [buf](https://buf.build) and `protoc-gen-go` installed to regenerate `numeric.pb.go`.
