"use client";

import { useRef, useState } from "react";

/**
 * Image upload with a single obvious button. The admin picks a picture from
 * their computer; it is uploaded immediately and the resulting address is
 * handed back to the parent form. Errors are plain-language and recovery is
 * always "pick the file again".
 */

export interface ImageUploadFieldProps {
  csrfToken: string;
  /** Called with the public URL path once the upload completes. */
  onUploaded: (url: string) => void;
  /** Visible label on the pick button. */
  buttonLabel?: string;
}

type UploadState =
  | { kind: "idle" }
  | { kind: "busy" }
  | { kind: "error"; message: string }
  | { kind: "done"; url: string };

export default function ImageUploadField({ csrfToken, onUploaded, buttonLabel }: ImageUploadFieldProps) {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [state, setState] = useState<UploadState>({ kind: "idle" });

  async function upload(file: File) {
    setState({ kind: "busy" });
    try {
      const formData = new FormData();
      formData.append("file", file);
      const response = await fetch("/api/v1/admin/uploads", {
        method: "POST",
        headers: { "X-CSRF-Token": csrfToken },
        body: formData,
      });
      if (!response.ok) {
        let message = "The picture could not be uploaded. Please try again.";
        try {
          const body = (await response.json()) as { error?: { code?: string; message?: string } };
          if (body.error?.code === "unsupported_type") {
            message = "That file is not a picture. Please choose a JPEG, PNG, WebP, or GIF image.";
          } else if (body.error?.code === "file_too_large" || body.error?.code === "invalid_upload") {
            message = "That picture is too large. Please choose one under 5 MB.";
          } else if (body.error?.message) {
            message = body.error.message;
          }
        } catch {
          // keep default message
        }
        setState({ kind: "error", message });
        return;
      }
      const body = (await response.json()) as { upload?: { url?: string } };
      const url = body.upload?.url;
      if (!url) {
        setState({ kind: "error", message: "The picture could not be uploaded. Please try again." });
        return;
      }
      setState({ kind: "done", url });
      onUploaded(url);
    } catch {
      setState({
        kind: "error",
        message: "The upload could not reach the server. Check your connection and try again.",
      });
    } finally {
      if (inputRef.current) {
        inputRef.current.value = "";
      }
    }
  }

  return (
    <div className="image-upload">
      <input
        ref={inputRef}
        type="file"
        accept="image/jpeg,image/png,image/webp,image/gif"
        className="image-upload-input"
        aria-label="Choose a picture from your computer"
        onChange={(event) => {
          const file = event.target.files?.[0];
          if (file) {
            void upload(file);
          }
        }}
      />
      <p className="image-upload-status" aria-live="polite">
        {state.kind === "busy" ? "Uploading the picture…" : null}
        {state.kind === "done" ? "Picture uploaded and added." : null}
        {state.kind === "error" ? <span className="form-error">{state.message}</span> : null}
      </p>
      {buttonLabel ? <span className="sr-only">{buttonLabel}</span> : null}
    </div>
  );
}
