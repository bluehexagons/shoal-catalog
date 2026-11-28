import { useEffect, useState } from "react";
import type { ComponentPropsWithoutRef } from "react";
import { catalogFetch } from "./api";
import { offlineEdition } from "./offline-api";

export function CatalogImage({ src, alt, ...props }: ComponentPropsWithoutRef<"img">) {
  const [loaded, setLoaded] = useState<{ src: string; url: string }>();
  useEffect(() => {
    if (!offlineEdition || !src) return;
    const request = new AbortController();
    let url: string | undefined;
    void catalogFetch(src, { signal: request.signal })
      .then((response) => {
        if (!response.ok) throw new Error("Image is unavailable.");
        return response.blob();
      })
      .then((blob) => {
        if (request.signal.aborted) return;
        url = URL.createObjectURL(blob);
        setLoaded({ src, url });
      })
      .catch(() => {
        // Keep the image's alternative text available if it cannot be loaded.
      });
    return () => {
      request.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [src]);
  return (
    <img
      alt={alt ?? ""}
      {...props}
      src={offlineEdition ? (loaded?.src === src ? loaded?.url : undefined) : src}
    />
  );
}

function downloadName(response: Response, path: string) {
  const disposition = response.headers.get("Content-Disposition") ?? "";
  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(disposition)?.[1];
  if (encoded) return decodeURIComponent(encoded);
  const plain = /filename=(?:"([^"]+)"|([^;\s]+))/i.exec(disposition);
  return (
    plain?.[1] ?? plain?.[2] ?? new URL(path, location.href).pathname.split("/").pop() ?? "download"
  );
}

type DownloadProps = Pick<ComponentPropsWithoutRef<"a">, "children" | "className"> & {
  href: string;
  download?: boolean;
};

export function CatalogDownload({ children, className, href, download }: DownloadProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  if (!offlineEdition)
    return (
      <a className={className} href={href} download={download}>
        {children}
      </a>
    );

  async function save() {
    setBusy(true);
    setError("");
    try {
      const response = await catalogFetch(href);
      if (!response.ok) {
        const result = await response.json().catch(() => ({}));
        throw new Error(result.error ?? "The download could not be prepared.");
      }
      const name = downloadName(response, href);
      const url = URL.createObjectURL(await response.blob());
      const link = document.createElement("a");
      link.href = url;
      link.download = name;
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 60_000);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "The download failed.");
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <button
        type="button"
        className={className ?? "text-button"}
        onClick={() => void save()}
        disabled={busy}
      >
        {children}
      </button>
      {error && (
        <span className="error" role="alert">
          {error}
        </span>
      )}
    </>
  );
}
