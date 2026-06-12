'use client';

import { useState } from 'react';
import type { CapturedRequest } from '@/lib/types';
import { statusColor, prettyJson, copyToClipboard } from '@/lib/api';

const METHOD_COLORS: Record<string, string> = {
  GET: 'var(--green)',
  POST: 'var(--accent)',
  PUT: 'var(--yellow)',
  PATCH: 'var(--yellow)',
  DELETE: 'var(--red)',
};

// ── CodeBlock ──────────────────────────────────────────────────────────────────

interface CodeBlockProps {
  title: string;
  content: string | null | undefined;
  lang?: string;
}

function CodeBlock({ title, content, lang }: CodeBlockProps) {
  const [copied, setCopied] = useState(false);
  if (!content) return null;
  const pretty = lang === 'json' ? (prettyJson(content) ?? content) : content;
  return (
    <div style={{ marginBottom: 16 }}>
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          marginBottom: 6,
        }}
      >
        <span
          style={{
            fontSize: 11,
            color: 'var(--muted)',
            textTransform: 'uppercase',
            letterSpacing: '0.05em',
          }}
        >
          {title}
        </span>
        <button
          style={{ padding: '2px 7px', fontSize: 10 }}
          onClick={() => {
            copyToClipboard(pretty);
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
          }}
        >
          {copied ? 'Copied!' : 'Copy'}
        </button>
      </div>
      <pre
        style={{
          background: 'var(--bg)',
          border: '1px solid var(--border)',
          borderRadius: 'var(--radius)',
          padding: '12px 14px',
          fontSize: 12,
          overflowX: 'auto',
          maxHeight: 300,
          overflowY: 'auto',
          color: 'var(--text)',
          lineHeight: 1.6,
          whiteSpace: 'pre-wrap',
          wordBreak: 'break-all',
        }}
      >
        {pretty}
      </pre>
    </div>
  );
}

// ── base64 body decoding ───────────────────────────────────────────────────────

/** Decode a base64 body into a displayable string.
 *  Returns a "[Binary content (N bytes)]" placeholder for non-text data. */
function decodeBody(base64: string | null): string | null {
  if (!base64) return null;
  try {
    const bin = atob(base64);
    // Quick UTF-8 validityity check: try to decode via TextDecoder.
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    const decoded = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
    return decoded;
  } catch {
    // Not valid UTF-8 — report as binary.
    const byteLen = base64.length * 0.75; // approximate original size
    return `[Binary content (${Math.round(byteLen)} bytes)]`;
  }
}

// ── RequestDetail ──────────────────────────────────────────────────────────────

interface RequestDetailProps {
  request: CapturedRequest;
  onClose: () => void;
  replayResult: boolean | null;
}

export function RequestDetail({ request, onClose, replayResult }: RequestDetailProps) {
  const req = request;
  const methodColor = METHOD_COLORS[req.method] ?? 'var(--text)';

  // New format: bodies are base64-encoded when body_encoding === "base64".
  const isBase64 = req.body_encoding === 'base64';
  const reqBody = isBase64 ? decodeBody(req.request_body) : req.request_body;
  const resBody = isBase64 ? decodeBody(req.response_body) : req.response_body;
  // Legacy structured-JSON format support (pre-body-capture rows are always null).
  let reqHeaders: string | null = null;
  let resHeaders: string | null = null;
  if (!isBase64) {
    try {
      const rb = req.request_body ? JSON.parse(req.request_body) : null;
      if (rb && typeof rb === 'object' && 'headers' in rb) {
        reqHeaders = JSON.stringify(rb.headers, null, 2);
      }
    } catch { /* not structured */ }
    try {
      const rb = req.response_body ? JSON.parse(req.response_body) : null;
      if (rb && typeof rb === 'object' && 'headers' in rb) {
        resHeaders = JSON.stringify(rb.headers, null, 2);
      }
    } catch { /* not structured */ }
  }

  return (
    <div
      style={{
        padding: '16px 20px',
        borderTop: '1px solid var(--border)',
        background: 'var(--surface)',
        overflowY: 'auto',
        flex: 1,
      }}
    >
      {/* Title bar */}
      <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 16 }}>
        <span style={{ fontFamily: 'var(--mono)', fontWeight: 700, color: methodColor }}>
          {req.method}
        </span>
        <span
          style={{
            fontFamily: 'var(--mono)',
            color: 'var(--text)',
            flex: 1,
            overflow: 'hidden',
            textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
          }}
        >
          {req.path}
        </span>
        <span style={{ fontFamily: 'var(--mono)', color: statusColor(req.status) }}>
          {req.status}
        </span>
        <span style={{ color: 'var(--muted)', fontSize: 12 }}>{req.duration_ms}ms</span>
        <button onClick={onClose} style={{ marginLeft: 4, padding: '2px 8px' }}>✕</button>
      </div>

      {/* Meta row */}
      <div
        style={{
          display: 'flex',
          gap: 20,
          marginBottom: 16,
          fontSize: 11,
          color: 'var(--muted)',
          fontFamily: 'var(--mono)',
          flexWrap: 'wrap',
        }}
      >
        <span>id: {req.id}</span>
        <span>captured: {new Date(req.captured_at).toLocaleString()}</span>
        <span>req: {req.request_bytes}b</span>
        <span>res: {req.response_bytes}b</span>
      </div>

      {/* Replay result banner */}
      {replayResult && (
        <div
          style={{
            marginBottom: 14,
            padding: '8px 12px',
            background: '#0d2a1a',
            border: '1px solid #1e5e30',
            borderRadius: 'var(--radius)',
            fontSize: 12,
            color: 'var(--green)',
            fontFamily: 'var(--mono)',
          }}
        >
          ↺ Replay queued — tunnel will forward this request again.
        </div>
      )}

      <CodeBlock title="Request Headers" content={reqHeaders} lang="json" />
      <CodeBlock title="Request Body" content={reqBody} lang="json" />
      <CodeBlock title="Response Headers" content={resHeaders} lang="json" />
      <CodeBlock title="Response Body" content={resBody} lang="json" />

      {!reqHeaders && !reqBody && !resHeaders && !resBody && (
        <div style={{ color: 'var(--muted)', fontSize: 12 }}>
          No body captured for this request.
        </div>
      )}
    </div>
  );
}
