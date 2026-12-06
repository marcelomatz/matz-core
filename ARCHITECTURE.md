# Arquitetura Interna — `matz-core`

`github.com/marcelomatz/matz-core` e a fundacao compartilhada em Go 1.27.3 de todos os softwares desktop e ferramentas administrativas da suite MATZ.

## 1. Grafo de Dependencias Internas (DAG Aciclico)

```mermaid
flowchart TD
    STD["Go 1.27 Standard Library"]
    DS["ds (RingBuffer, LRUCache, S3FIFO, MinHeap, TimingWheel, BloomFilter)"]
    INT["integrity (SHA256, HMAC, ReplayWindow, ForensicChain, MerkleTree, HLC)"]
    GRP["graph (TopologicalSort, CascadeRestartPlan, ModuleRegistry)"]
    TXT["text (PieceTable, MyersDiff, RadixTree, FuzzyMatch, BM25Index)"]
    FLW["flow (StripedLockManager, Saga, Coalescer, GCRA, TokenBucket, CircuitBreaker, Backoff, Actor, LocalEventBus)"]
    TEL["telemetry (WelfordCUSUM, MADDetector, ShannonEntropy, AliasSampler, Joaat, IdentityGraph, VerifyKinematics)"]
    SPA["spatial (SpatialGrid, PolygonZone, AStar)"]
    ALG["algorithms (Fachada Retrocompativel via Generic Type Aliases)"]
    DIF["diff (Unified Diff + SmartPatch + text.MyersDiff)"]
    HTP["httpengine (HTTP Engine + flow.CircuitBreaker/Backoff)"]
    SQL["sqlite (SQLite WAL + ds.BloomFilter Guard)"]

    STD --> DS & INT & GRP & TXT
    DS & INT --> FLW
    DS --> TEL & SPA & SQL
    TXT --> DIF
    FLW --> HTP
    DS & INT & GRP & TXT & FLW & TEL & SPA --> ALG
```

## 2. Principios de Design (FCIS + DOD + Zero Breaking Changes)

1. **Functional Core, Imperative Shell (FCIS)**:
   - Primitivas temporais e estocasticas (`LRUCache`, `S3FIFO`, `GCRALimiter`, `TokenBucket`, `CircuitBreaker`, `ExponentialBackoff`, `HybridLogicalClock`, `AliasSampler`) recebem `nowMs`/`physMs` e geradores `rngFloat` por parametro, permitindo testes unitarios instantaneos e 100% deterministicos sem `time.Sleep`.
2. **Data-Oriented Design (DOD)**:
   - `LRUCache` utiliza listas duplamente encadeadas intrusivas em slices paralelos; `BloomFilter` empacota bitsets em `[]uint64` com dupla hash SplitMix64/FNV-1a; `SpatialGrid` empacota coordenadas 3D + bucket em chaves `uint64`.
3. **Evolucao Aditiva Estrita (Regra 6)**:
   - O pacote `github.com/marcelomatz/matz-core/algorithms` preserva todas as assinaturas historicas por meio de *generic type aliases* do Go 1.27, permitindo migracao gradual dos consumidores para os subpacotes especificos (`ds`, `flow`, `graph`, `integrity`, `text`, `telemetry`, `spatial`).
