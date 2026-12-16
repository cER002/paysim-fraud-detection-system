package paysim

// Maps CSV transaction type strings to their seeded primary keys in transaction_type
var typeCodes = map[string]int32{
	"CASH_IN":  0,
	"CASH_OUT": 1,
	"DEBIT":    2,
	"PAYMENT":  3,
	"TRANSFER": 4,
}

// TypeCode returns the database code for a PaySim transaction type and
// reports whether the name is known.
func TypeCode(name string) (int32, bool) {
	val, ok := typeCodes[name]

	return val, ok
}
