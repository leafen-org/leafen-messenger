// A live connection the server gave its address for — it answers what it is
// asked — and that then doesn't open, by a WebSocket or by plain requests
// (@leafen/shared-web/liveSocket), is stopped on the way: by the reader's own
// network, or a proxy before the server. Said as that once it happened so
// often in a row, not as a connection still on its way.
export const STOPPED_AFTER = 3;
