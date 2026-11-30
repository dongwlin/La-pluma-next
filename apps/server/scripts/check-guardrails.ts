import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { analyzeSources, collectServerSources } from './guardrails.ts';
import type { GuardrailViolation } from './guardrails.ts';
import { isDirectExecution } from './scriptSupport.ts';
import { checkTypeScriptPin } from './toolchain.ts';

const defaultServerRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

export interface GuardrailsRunOptions {
  serverRoot: string;
  repoRoot: string;
}

export interface GuardrailsEvaluation {
  exitCode: number;
  lines: string[];
  violations: GuardrailViolation[];
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function evaluateGuardrails(options: GuardrailsRunOptions): GuardrailsEvaluation {
  const lines: string[] = [];
  const pinProblems: string[] = [];

  try {
    const pin = checkTypeScriptPin({ serverDir: options.serverRoot, repoRoot: options.repoRoot });
    lines.push(
      `TypeScript pin: declared ${pin.facts.declared ?? 'missing'}, ` +
        `lockfile ${pin.facts.lockfileSpecifier ?? 'missing'} -> ${pin.facts.lockfileVersion ?? 'missing'}, ` +
        `installed ${pin.facts.installedVersion ?? 'missing'}.`
    );
    pinProblems.push(...pin.problems);
  } catch (error) {
    lines.push(`TypeScript pin: cannot verify (${errorMessage(error)}).`);
    pinProblems.push('工具链版本无法核对；缺少 package.json、pnpm-lock.yaml 或安装依赖时按失败处理');
  }
  for (const problem of pinProblems) lines.push(`✗ ${problem}`);

  const sources = collectServerSources(options.serverRoot);
  const violations = analyzeSources(sources);
  lines.push(`Guardrail scope: ${sources.length} TypeScript file(s), ${violations.length} occurrence(s).`);

  for (const violation of violations) {
    lines.push(`✗ [${violation.rule}] ${violation.file}:${violation.line} ${violation.message}`);
  }

  const exitCode = pinProblems.length > 0 || violations.length > 0 ? 1 : 0;
  lines.push(exitCode === 0 ? 'Guardrails passed.' : 'Guardrails failed.');
  return { exitCode, lines, violations };
}

if (isDirectExecution(import.meta.url)) {
  const evaluation = evaluateGuardrails({
    serverRoot: defaultServerRoot,
    repoRoot: path.resolve(defaultServerRoot, '..', '..')
  });
  for (const line of evaluation.lines) {
    if (line.startsWith('✗') || line.startsWith('Guardrails failed.')) {
      console.error(line);
    } else {
      console.log(line);
    }
  }
  process.exitCode = evaluation.exitCode;
}
