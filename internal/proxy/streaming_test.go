package proxy

import "testing"

// Guarantees for step 6 (streaming). Use httptest servers that emit SSE; never a real provider.

func TestStream_ClientDisconnectCancelsUpstream(t *testing.T) {
	t.Skip("TODO: client closes the connection mid-stream -> upstream request ctx is cancelled within 1s; no goroutine leak")
}

func TestStream_LongStreamNotCutByClientTimeout(t *testing.T) {
	t.Skip("TODO: fake upstream streams for longer than providers.*.timeout; stream completes (http.Client.Timeout covers body reads)")
}

func TestStream_LongStreamNotCutByServerWriteTimeout(t *testing.T) {
	t.Skip("TODO: stream longer than server.write_timeout completes (extend deadline per chunk via http.ResponseController)")
}

func TestStream_IdleUpstreamIsTerminated(t *testing.T) {
	t.Skip("TODO: upstream sends nothing for > idle timeout -> SSE error event, upstream closed, metric incremented")
}

func TestStream_UpstreamErrorAfterFirstChunkSendsSSEError(t *testing.T) {
	t.Skip("TODO: upstream drops after 3 chunks -> client gets 3 chunks + one error event, no [DONE], no fallback")
}

func TestStream_RecordsProviderAndTTFT(t *testing.T) {
	t.Skip("TODO: metrics show the real provider label (not 'unknown') and one time-to-first-token observation")
}

func TestStream_UsageIsChargedAtEnd(t *testing.T) {
	t.Skip("TODO: final usage from the provider is committed to the budget; trackedStream's len/4 estimate removed")
}

func TestStream_ErrorIsNotRecordedAsSuccess(t *testing.T) {
	t.Skip("TODO: regression for trackedStream.Close always recording status=success")
}
