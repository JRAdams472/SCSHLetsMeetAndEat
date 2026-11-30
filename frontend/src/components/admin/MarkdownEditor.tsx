"use client";

import { useCallback, useEffect, useRef, useState } from "react";

/**
 * Senior-friendly Markdown editor: one large writing area plus a "Preview"
 * button that shows exactly what members will see, rendered by the backend's
 * own sanitized Markdown pipeline. Formatting help is written in plain
 * language with examples — the word "Markdown" never appears unexplained.
 */

export interface MarkdownEditorProps {
  id: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  csrfToken: string;
  rows?: number;
  /** When true, an upload helper for inserting images is shown. */
  onInsertImage?: () => void;
}

type PreviewState =
  | { kind: "hidden" }
  | { kind: "loading" }
  | { kind: "ready"; html: string }
  | { kind: "error" };

export default function MarkdownEditor({
  id,
  label,
  value,
  onChange,
  csrfToken,
  rows = 12,
  onInsertImage,
}: MarkdownEditorProps) {
  const [preview, setPreview] = useState<PreviewState>({ kind: "hidden" });
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const renderPreview = useCallback(async () => {
    setPreview({ kind: "loading" });
    try {
      const response = await fetch("/api/v1/admin/markdown-preview", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token": csrfToken,
        },
        body: JSON.stringify({ markdown: value }),
      });
      if (!response.ok) {
        setPreview({ kind: "error" });
        return;
      }
      const body = (await response.json()) as { html?: string };
      setPreview({ kind: "ready", html: body.html ?? "" });
    } catch {
      setPreview({ kind: "error" });
    }
  }, [csrfToken, value]);

  // Keep an open preview fresh as the author types, with a short pause so a
  // sentence does not fire a dozen requests.
  useEffect(() => {
    if (preview.kind !== "ready") {
      return;
    }
    if (debounceRef.current) {
      clearTimeout(debounceRef.current);
    }
    debounceRef.current = setTimeout(() => {
      void renderPreview();
    }, 500);
    return () => {
      if (debounceRef.current) {
        clearTimeout(debounceRef.current);
      }
    };
  }, [value, preview.kind, renderPreview]);

  return (
    <div className="markdown-editor">
      <div className="markdown-editor-heading">
        <label htmlFor={id} className="form-label">
          {label}
        </label>
        <div className="markdown-editor-actions">
          {onInsertImage ? (
            <button type="button" className="button button-secondary" onClick={onInsertImage}>
              Add a picture
            </button>
          ) : null}
          <button
            type="button"
            className="button button-secondary"
            onClick={() => {
              if (preview.kind === "hidden") {
                void renderPreview();
              } else {
                setPreview({ kind: "hidden" });
              }
            }}
          >
            {preview.kind === "hidden" ? "Preview" : "Hide preview"}
          </button>
        </div>
      </div>

      <textarea
        id={id}
        className="form-input markdown-textarea"
        rows={rows}
        value={value}
        onChange={(event) => onChange(event.target.value)}
      />

      <details className="markdown-help">
        <summary>How do I format the text?</summary>
        <div className="markdown-help-body">
          <p>Type mostly as you normally would. A few simple marks add formatting:</p>
          <ul>
            <li>
              A line starting with <code>##</code> becomes a heading, like{" "}
              <code>## Menu for the evening</code>
            </li>
            <li>
              Surround words with two asterisks for <strong>bold</strong>:{" "}
              <code>**important**</code>
            </li>
            <li>
              Surround words with one asterisk for <em>italic</em>: <code>*gentle*</code>
            </li>
            <li>
              A line starting with a dash becomes a bullet point: <code>- First item</code>
            </li>
            <li>
              Links are written as <code>[the words to click](https://example.com)</code>
            </li>
            <li>
              Pictures are added with the <strong>Add a picture</strong> button, or written as{" "}
              <code>![description](/api/v1/uploads/image-file.png)</code>
            </li>
          </ul>
          <p>
            Press <strong>Preview</strong> at any time to see exactly what members will see.
          </p>
        </div>
      </details>

      {preview.kind !== "hidden" ? (
        <div className="markdown-preview" aria-live="polite">
          <p className="markdown-preview-label">This is what members will see:</p>
          {preview.kind === "loading" ? (
            <p>Preparing the preview…</p>
          ) : null}
          {preview.kind === "error" ? (
            <p className="form-error">
              The preview could not be prepared right now. Your text is still safe in the box
              above — try again in a moment.
            </p>
          ) : null}
          {preview.kind === "ready" ? (
            <div
              className="rendered-content"
              dangerouslySetInnerHTML={{ __html: preview.html }}
            />
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
