package metrics

import "sync/atomic"

type CacheMetrics struct {
    Hits           atomic.Int64
    Misses         atomic.Int64
    NegativeHits   atomic.Int64
    Errors         atomic.Int64
    SetFailures    atomic.Int64
    DBLookups      atomic.Int64
    SharedRequests atomic.Int64
}

type Snapshot struct {
    Hits           int64 `json:"hits"`
    Misses         int64 `json:"misses"`
    NegativeHits   int64 `json:"negative_hits"`
    Errors         int64 `json:"errors"`
    SetFailures    int64 `json:"set_failures"`
    DBLookups      int64 `json:"db_lookups"`
    SharedRequests int64 `json:"shared_requests"`

    HitRatio float64 `json:"hit_ratio"`
}

func (m *CacheMetrics) Snapshot() Snapshot {
    hits := m.Hits.Load()
    misses := m.Misses.Load()

    total := hits + misses

    var ratio float64

    if total > 0 {
        ratio = float64(hits) / float64(total) * 100
    }

    return Snapshot{
        Hits:           hits,
        Misses:         misses,
        NegativeHits:   m.NegativeHits.Load(),
        Errors:         m.Errors.Load(),
        SetFailures:    m.SetFailures.Load(),
        DBLookups:      m.DBLookups.Load(),
        SharedRequests: m.SharedRequests.Load(),
        HitRatio:       ratio,
    }
}