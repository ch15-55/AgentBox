import { useEffect, useRef } from "react";
import * as monaco from "monaco-editor/esm/vs/editor/editor.api";
import "monaco-editor/esm/vs/basic-languages/python/python.contribution";
import Worker from "monaco-editor/esm/vs/editor/editor.worker?worker";

Object.assign(window, { MonacoEnvironment: { getWorker: () => new Worker() } });
export default function Editor({
  code,
  change,
  light,
  run,
}: {
  code: string;
  change: (s: string) => void;
  light: boolean;
  run: () => void;
}) {
  const el = useRef<HTMLDivElement>(null),
    editor = useRef<monaco.editor.IStandaloneCodeEditor | null>(null);
  const callback = useRef(run);
  callback.current = run;
  useEffect(() => {
    const m = monaco.editor.create(el.current!, {
      value: code,
      language: "python",
      automaticLayout: true,
      theme: light ? "vs" : "vs-dark",
      fontSize: 15,
      lineHeight: 25,
      minimap: { enabled: false },
      padding: { top: 18 },
      scrollBeyondLastLine: false,
      wordWrap: "on",
      tabSize: 4,
    });
    editor.current = m;
    m.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.Enter, () =>
      callback.current(),
    );
    m.onDidChangeModelContent(() => change(m.getValue()));
    return () => {
      const model = m.getModel();
      m.dispose();
      model?.dispose();
    };
  }, []);
  useEffect(() => {
    if (editor.current?.getValue() !== code) editor.current?.setValue(code);
  }, [code]);
  useEffect(() => monaco.editor.setTheme(light ? "vs" : "vs-dark"), [light]);
  return <div className="editor" ref={el} />;
}
