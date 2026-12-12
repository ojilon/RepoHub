import { useEffect, useState } from "react";
import { Hub, FileData } from "../wails/hub";
import { Badge, Btn, ErrorMsg, Loading } from "../components";
import { navigate } from "../App";

/** Tiny regex highlighter — light enough for a Celeron, no code-mirror. */
function highlight(code: string, lang: string): { t: string; c: string }[] {
  const kw = {
    go: "func|package|import|type|struct|interface|map|chan|go|defer|return|if|else|for|range|switch|case|default|select|var|const|func",
    typescript: "import|export|from|const|let|var|function|return|if|else|for|while|class|extends|implements|interface|type|new|async|await|try|catch|finally|throw|typeof|instanceof|default|switch|case",
    javascript: "import|export|from|const|let|var|function|return|if|else|for|while|class|extends|new|async|await|try|catch|throw|typeof|default|switch|case",
    python: "def|class|import|from|return|if|elif|else|for|while|try|except|finally|with|as|lambda|yield|None|True|False|and|or|not|in|is|pass|raise",
    java: "public|private|protected|class|interface|extends|implements|static|final|void|int|String|new|return|if|else|for|while|try|catch|throw|import|package",
    kotlin: "fun|val|var|class|object|interface|package|import|return|if|else|for|while|when|try|catch|null|true|false",
    rust: "fn|let|mut|struct|enum|impl|trait|pub|use|mod|return|if|else|for|while|match|loop|const|static|crate|self",
    shell: "if|then|else|fi|for|do|done|while|case|esac|function|return|echo|export|local",
    sql: "SELECT|FROM|WHERE|INSERT|INTO|VALUES|UPDATE|SET|DELETE|CREATE|TABLE|DROP|ALTER|JOIN|LEFT|RIGHT|INNER|OUTER|ON|GROUP|ORDER|BY|LIMIT|AS|AND|OR|NOT|NULL",
  }[lang];
  const out: { t: string; c: string }[] = [];
  const re = kw
    ? new RegExp(`(//.*|#.*|/\\*[\\s\\S]*?\\*/|"(?:[^"\\\\]|\\\\.)*"|'(?:[^'\\\\]|\\\\.)*'|\\b(?:${kw})\\b|\\b\\d+(?:\\.\\d+)?\\b)`, "g")
    : /(\/\/.*|"(?:[^"\\]|\\.)*"|'[^']*'|\b\d+\b)/g;
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(code))) {
    if (m.index > last) out.push({ t: code.slice(last, m.index), c: "" });
    const tok = m[0];
    let c = "text-sky-300";
    if (tok.startsWith("//") || tok.startsWith("#") || tok.startsWith("/*")) c = "text-zinc-500";
    else if (tok.startsWith('"') || tok.startsWith("'")) c = "text-emerald-300";
    else if (/^\d/.test(tok)) c = "text-amber-300";
    else c = "text-purple-300";
    out.push({ t: tok, c });
    last = m.index + tok.length;
  }
  if (last < code.length) out.push({ t: code.slice(last), c: "" });
  return out;
}

export default function FileView({ id, path }: { id: number; path: string }) {
  const [file, setFile] = useState<FileData | null>(null);
  const [err, setErr] = useState<string | null>(null);
  useEffect(() => {
    Hub.FileContent(id, path)
      .then(setFile)
      .catch((e) => setErr(String(e)));
  }, [id, path]);

  if (!file && !err) return <Loading what="file" />;
  const dir = path.includes("/") ? path.slice(0, path.lastIndexOf("/")) : "";
  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3">
        <Btn onClick={() => navigate(`#/repo/${id}/tree`)}>← Tree</Btn>
        <h1 className="font-mono text-lg">{path}</h1>
        {file && <Badge kind="info">{file.language}</Badge>}
        <span className="text-xs text-zinc-500">{file ? `${file.content.split("\n").length} lines` : ""}</span>
      </div>
      <ErrorMsg err={err} />
      {file && (
        <pre className="scroll rounded border border-zinc-800 bg-zinc-950 p-4 text-xs leading-5 font-mono" style={{ maxHeight: "70vh" }}>
          {highlight(file.content, file.language).map((seg, i) => (
            <span key={i} className={seg.c}>{seg.t}</span>
          ))}
        </pre>
      )}
    </div>
  );
}
