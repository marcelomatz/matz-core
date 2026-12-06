package algorithms

import "github.com/marcelomatz/matz-core/telemetry"

type AliasEntry[T any] = telemetry.AliasEntry[T]
type AliasSampler[T any] = telemetry.AliasSampler[T]

func NewAliasTable[T any](entries []AliasEntry[T]) *AliasSampler[T] {
	return telemetry.NewAliasTable(entries)
}
