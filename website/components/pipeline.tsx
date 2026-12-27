const stages = [
  ["Lex", "Tokens and the --! mode line"],
  ["Parse", "AST, with sugar expanded"],
  ["Check", "Const rules, then types"],
  ["Fold", "Constant expressions"],
  ["Emit", "Bytecode, types erased"],
  ["Run", "Stack VM in Go"],
];

export function Pipeline() {
  return (
    <ol className="not-prose my-8 grid gap-px overflow-hidden rounded-lg border border-line bg-line sm:grid-cols-3 xl:grid-cols-6">
      {stages.map(([name, text], i) => (
        <li key={name} className="bg-canvas p-4">
          <span className="font-mono text-xs text-muted">{i + 1}</span>
          <p className="mt-1 font-semibold text-ink">{name}</p>
          <p className="mt-1 text-[0.8125rem] leading-snug text-muted">
            {text}
          </p>
        </li>
      ))}
    </ol>
  );
}
