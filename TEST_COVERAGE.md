# Relatorio de Cobertura de Testes — `matz-core`

Todos os subpacotes de algoritmos e motores compartilhados do `matz-core` possuem suites de testes deterministicas (sem dependencia de relogio real ou rede externa, utilizando injecao FCIS e `httptest.Server` local).

## Pacotes Cobertos

| Pacote | Arquivo de Teste | Escopo Verificado |
| :--- | :--- | :--- |
| `matz-core/ds` | [ds_test.go](file:///d:/Writtt/matz-core/ds/ds_test.go) | `RingBuffer`, `LRUCache` (TTL + despejo), `S3FIFO` (resistencia a scan pollution + Ghost promotion), `MinHeap`, `TimingWheel` (multi-rounds) e `BloomFilter` (zero falsos negativos + taxa FP). |
| `matz-core/flow` | [flow_test.go](file:///d:/Writtt/matz-core/flow/flow_test.go) | `StripedLockManager` (lexicografico + timeout + purge), `ExecuteSaga` (rollback reverso), `WriteBehindCoalescer`, `GCRALimiter`, `TokenBucket`, `CircuitBreaker` (`Closed/Open/HalfOpen`), `ExponentialBackoff` (Full Jitter), `Actor` (concorrencia CSP) e `LocalEventBus` (RingBuffer + ForensicChain + Bridge). |
| `matz-core/graph` | [graph_test.go](file:///d:/Writtt/matz-core/graph/graph_test.go) | `TopologicalSort` (ondas paralelas + ciclos), `CascadeRestartPlan` e `ModuleRegistry` (boot paralelo, rollback em falha e restart parcial de impacto). |
| `matz-core/integrity` | [integrity_test.go](file:///d:/Writtt/matz-core/integrity/integrity_test.go) | `SHA256`, `HMACSHA256`, `ConstantTimeEquals`, `ReplayWindow`, `ForensicChain`, `VerifyForensicSnapshot`, `MerkleTree` (`GenerateProof`, `VerifyMerkleProof`, `DiffMerkleLeaves`) e `HybridLogicalClock` (clock skew + causalidade + deriva). |
| `matz-core/text` | [text_test.go](file:///d:/Writtt/matz-core/text/text_test.go) | `PieceTable` (UTF-8 multibyte + `Undo`/`Redo` + `Slice`), `MyersDiff` (`O((N+M)D)`), `RadixTree` (split/merge/prefix), `FuzzyMatch`/`FuzzyRank` (CamelCase + fronteiras) e `BM25Index`. |
| `matz-core/telemetry` | [telemetry_test.go](file:///d:/Writtt/matz-core/telemetry/telemetry_test.go) | `WelfordCUSUM`, `MADDetector` (isolamento de outliers extremos), `ShannonEntropy`, `VerifyKinematics`, `IdentityGraph`, `AliasSampler` e `Joaat`. |
| `matz-core/spatial` | [spatial_test.go](file:///d:/Writtt/matz-core/spatial/spatial_test.go) | `SpatialGrid` 2D/3D (`Insert`, `Update`, `Remove`, `QueryRadius`), `PolygonZone` e `AStar`. |
| `matz-core/algorithms` | [algorithms_test.go](file:///d:/Writtt/matz-core/algorithms/algorithms_test.go) | Regressao integral da fachada retrocompativel Go 1.27. |
| `matz-core/diff` | [diff_test.go](file:///d:/Writtt/matz-core/diff/diff_test.go) | `ParseUnifiedDiff`, `ComputeLineDiff` (sobre `text.MyersDiff`), `FormatUnifiedPatch` e cascata `ApplySmartPatch` em 4 niveis. |
| `matz-core/httpengine` | [httpengine_test.go](file:///d:/Writtt/matz-core/httpengine/httpengine_test.go) | Interpolacao de variaveis, autenticacao (`bearer`, `basic`, `apikey`), retries com `ExponentialBackoff` e abertura de `CircuitBreaker` por host. |
| `matz-core/sqlite` | [sqlite_test.go](file:///d:/Writtt/matz-core/sqlite/sqlite_test.go) | Abertura SQLite WAL (`OpenWAL`) e pre-filtro `BloomKeyGuard`. |
| `matz-core/terminal` | [pty_hardening_test.go](file:///d:/Writtt/matz-core/terminal/pty_hardening_test.go), [manager_edge_test.go](file:///d:/Writtt/matz-core/terminal/manager_edge_test.go) | `UTF8Carry` (todas as posicoes de corte), `outputBatcher`, `KillTree` (arvore de processos), `Manager` em modo legado e `Options{Unified, BatchWindow}`, codigo de saida e encerramento natural no ConPTY, validacoes de entrada. Cobertura 88%. |

## Comando de Verificacao

```powershell
Set-Location D:\Writtt\matz-core
go test -v -cover ./ds/... ./flow/... ./graph/... ./integrity/... ./text/... ./telemetry/... ./spatial/... ./algorithms/... ./diff/... ./httpengine/... ./sqlite/... ./terminal/...
```
