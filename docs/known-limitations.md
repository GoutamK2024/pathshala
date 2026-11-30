# Known Limitations

## AI evaluator request lifecycle locking (M5.4)

When `PATHSHALA_EVALUATOR=ai`, AI evaluation runs inside the request lifecycle while holding the server lifecycle lock for submit/evaluate/adaptive paths (same serialization model as before M5.4). Gemini/provider latency can therefore block concurrent lifecycle operations for the affected lesson/runtime path.

This is an accepted M5.4 limitation. It preserves existing atomicity and avoids progress/adaptive mutation on evaluation failure. Future optimization can snapshot required state and evaluate outside the lock, with careful handling of lifecycle/reset/concurrency boundaries.
