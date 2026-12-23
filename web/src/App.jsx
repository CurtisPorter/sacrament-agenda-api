import { useState } from "react";

const STORAGE_KEY = "sacrament-program-api-key";

export default function App() {
  const [text, setText] = useState("");
  const [apiKey, setApiKey] = useState(() => localStorage.getItem(STORAGE_KEY) || "");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState(null);

  async function handleSubmit(event) {
    event.preventDefault();
    setError("");
    setResult(null);
    setLoading(true);

    try {
      localStorage.setItem(STORAGE_KEY, apiKey);
      const response = await fetch("/api/programs", {
        method: "POST",
        headers: {
          "Content-Type": "text/plain",
          "X-API-Key": apiKey,
        },
        body: text,
      });

      let data = null;
      try {
        data = await response.json();
      } catch {
        // Response was not JSON; fall back to the status text below.
      }

      if (!response.ok) {
        throw new Error(data?.error || `Request failed with status ${response.status}`);
      }
      setResult(data);
    } catch (err) {
      setError(err.message || "Request failed");
    } finally {
      setLoading(false);
    }
  }

  return (
    <main className="page">
      <header>
        <h1>Sacrament Program</h1>
        <p>
          Enter the meeting details as free text. The date is inferred from the text,
          or defaults to the next Sunday. <a href="/docs">API docs</a>
        </p>
      </header>

      <form onSubmit={handleSubmit}>
        <label htmlFor="api-key">API key</label>
        <input
          id="api-key"
          type="password"
          autoComplete="off"
          value={apiKey}
          onChange={(event) => setApiKey(event.target.value)}
          placeholder="X-API-Key"
        />

        <label htmlFor="details">Meeting details</label>
        <textarea
          id="details"
          rows={12}
          value={text}
          onChange={(event) => setText(event.target.value)}
          placeholder={
            "2026-12-27\nBishop Alan Reed presides. Ann Lee speaks on faith. " +
            "Opening hymn: Amazing Grace, number 23."
          }
          required
        />

        <button type="submit" disabled={loading || !text.trim() || !apiKey.trim()}>
          {loading ? "Sending..." : "Create or update program"}
        </button>
      </form>

      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}

      {result && (
        <section className="result" aria-live="polite">
          <h2>{result.message || "Program saved"}</h2>
          <p>
            Date: <strong>{result.date}</strong>
          </p>
          {result.drive_files?.length > 0 && (
            <p>
              Google Drive:{" "}
              {result.drive_files.map((file, index) => (
                <span key={file.id || file.name}>
                  {index > 0 && ", "}
                  <a href={file.link} target="_blank" rel="noreferrer">
                    {file.name}
                  </a>
                </span>
              ))}
            </p>
          )}
          <details>
            <summary>Program JSON</summary>
            <pre>{JSON.stringify(result.program, null, 2)}</pre>
          </details>
        </section>
      )}
    </main>
  );
}
