# nproto

`encoding/nproto` carries the numeric types in protocol buffer messages. It is a module of its own, so the core library stays free of dependencies: only a program that imports it takes on the protocol buffer runtime.

```bash
go get github.com/nehemming/numeric/encoding/nproto
```

There are two ways to put a number on the wire, and the package supports both for every type.

| | Binary messages | `google.type.Decimal` |
|---|---|---|
| For | closed systems, where every reader knows the form | public interfaces, and readers in any language |
| On the wire | the type's own binary form, in a `bytes` field | Google's standard type: the number as decimal text |
| What survives | everything, including NaN, overflow and both inexact marks | plain numbers only; anything else is refused in both directions |

## The binary messages

Defined in [`proto/numeric/v1/numeric.proto`](proto/numeric/v1/numeric.proto), which documents each layout byte by byte for readers in other languages.

| Message | Go type | Bytes | Make | Read |
|---|---|--:|---|---|
| `numeric.v1.Numeric` | `n256.Numeric` | 32 | `New` | `AsNumeric` |
| `numeric.v1.Numeric24` | `n192.Numeric` | 24 | `New24` | `AsNumeric24` |
| `numeric.v1.N128` | `n128.Numeric` | 16 | `New128` | `AsN128` |
| `numeric.v1.I128` | `i128.Int` | 16 | `NewI128` | `AsI128` |
| `numeric.v1.U128` | `u128.Int` | 16 | `NewU128` | `AsU128` |
| `numeric.v1.I256` | `i256.Int` | 32 | `NewI256` | `AsI256` |
| `numeric.v1.U256` | `u256.Int` | 32 | `NewU256` | `AsU256` |

`Numeric` and `Numeric24` are named for their size in bytes. They were published before the types were renamed by their size in bits, and keep their names so that existing `.proto` files and generated code go on working.

```proto
import "numeric/v1/numeric.proto";

message Level {
  numeric.v1.N128 price = 1;
  numeric.v1.U256 quantity = 2;
}
```

```go
level := &pb.Level{Price: nproto.New128(price), Quantity: nproto.NewU256(qty)}

price, err := level.GetPrice().AsN128()
qty, err := level.GetQuantity().AsU256()
```

- **The value is the type's `AppendBinary`**: for a decimal, the layout its package README gives; for an integer, the number in two's complement, most significant byte first.
- **An empty value is zero**, so a message with no fields set is zero, as proto3 expects. A field that was never set reads as zero too. Test the field against `nil` first where absent and zero must differ.
- **A nil error means well-formed bytes, not an ordinary number.** A decimal that was written as NaN is read as NaN. Check `IsExact` where only an ordinary number will do.
- **Widths read each other.** The three decimal messages accept each other's bytes, and each integer message accepts the other width of its own sign, so a field can be widened while older writers are still running. Narrowing a decimal that does not fit gives an overflow or an inexact value, as the conversion methods do. Narrowing an integer that does not fit is an error, since an integer cannot record that it overflowed.
- **`Set` refills a message in place** with no allocation, for a message that is filled, sent and filled again. Reading allocates nothing.

## google.type.Decimal

| Go type | Write | Read |
|---|---|---|
| `n256.Numeric` | `NewDecimal` | `FromDecimal` |
| `n192.Numeric` | `NewDecimal24` | `FromDecimal24` |
| `n128.Numeric` | `NewDecimal128` | `FromDecimal128` |
| `i128.Int`, `u128.Int`, `i256.Int`, `u256.Int` | `NewDecimalI128`, … | `FromDecimalI128`, … |

A `Decimal` can only hold a plain number, so both directions are strict.

- Writing a decimal that is NaN, overflowed or inexact returns an error wrapping `numeric.ErrNotExact`. Writing an integer cannot fail.
- Reading a decimal accepts every form a `Decimal` allows, and refuses a value the type does not hold exactly: one that is out of range or has more decimal places than the type.
- Reading an integer accepts digits after an optional sign. Text with a decimal point or an exponent is refused, and not read as the whole number it may stand for.

## Generated code

`numeric.pb.go` is generated from the `.proto` file with [buf](https://buf.build) and `protoc-gen-go`. After changing the `.proto` file, run `go generate ./...` in this directory.
