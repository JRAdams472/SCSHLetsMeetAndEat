"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import MarkdownEditor from "@/components/admin/MarkdownEditor";
import ImageUploadField from "@/components/admin/ImageUploadField";

/**
 * Editor for one CMS text block — the words that appear on public pages.
 * One large writing area, a preview, and a save button with honest feedback.
 */

export interface ContentEditorProps {
  contentKey: string;
  initialMarkdown: string;
  csrfToken: string;
}

type SaveState =
  | { kind: "idle" }
  | { kind: "busy" }
  | { kind: "saved" }
  | { kind: "error"; message: string };

export default function ContentEditor({ contentKey, initialMarkdown, csrfToken }: ContentEditorProps) {
  const router = useRouter();
  const [markdown, setMarkdown] = useState(initialMarkdown);
  const [state, setState] = useState<SaveState>({ kind: "idle" });

  async function save() {
    if (!markdown.trim()) {
      setState({ kind: "error", message: "Please write some text before saving." });
      return;
    }
    setState({ kind: "busy" });
    try {
      const response = await fetch(`/api/v1/admin/content/${encodeURIComponent(contentKey)}`, {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token": csrfToken,
        },
        body: JSON.stringify({ content_md: markdown }),
      });
      if (!response.ok) {
        let message = "The text could not be saved. Please try again.";
        try {
          const body = (await response.json()) as { error?: { message?: string } };
          if (body.error?.message) {
            message = body.error.message;
          }
        } catch {
          // keep default
        }
        setState({ kind: "error", message });
        return;
      }
      setState({ kind: "saved" });
      router.refresh();
    } catch {
      setState({
        kind: "error",
        message: "The save could not reach the server. Check your connection and try again.",
      });
    }
  }

  return (
    <div className="content-editor">
      <MarkdownEditor
        id="content-markdown"
        label="Page text"
        value={markdown}
        onChange={(text) => {
          setMarkdown(text);
          if (state.kind === "saved") {
            setState({ kind: "idle" });
          }
        }}
        csrfToken={csrfToken}
        rows={14}
      />
      <div className="form-field form-insert-image">
        <span className="form-label">Add a picture inside the text</span>
        <ImageUploadField
          csrfToken={csrfToken}
          buttonLabel="Insert picture into page text"
          onUploaded={(url) =>
            setMarkdown(
              `${markdown}${markdown.endsWith("\n") || markdown === "" ? "" : "\n"}\n![Picture](${url})\n`,
            )
          }
        />
      </div>

      <div className="form-actions">
        <button
          type="button"
          className="button button-primary button-large"
          disabled={state.kind === "busy"}
          onClick={() => void save()}
        >
          {state.kind === "busy" ? "Saving…" : "Save this text"}
        </button>
        {state.kind === "saved" ? (
          <p className="form-success" role="status">
            Saved. The new text is live on the site now.
          </p>
        ) : null}
        {state.kind === "error" ? (
          <p className="form-error" role="alert">
            {state.message}
          </p>
        ) : null}
      </div>
    </div>
  );
}
