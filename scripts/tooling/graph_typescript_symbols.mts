import { readFileSync } from "node:fs";
import { basename, dirname, relative, resolve } from "node:path";
import ts from "typescript";

const root = process.cwd();
const files: string[] = JSON.parse(readFileSync(0, "utf8"));
const records: { file: string; line: number; name: string; kind: string; target?: string }[] = [];
const configurations = new Map<string, ts.CompilerOptions>();

function compilerOptions(file: string): ts.CompilerOptions {
  const config = ts.findConfigFile(dirname(file), ts.sys.fileExists);
  if (!config) return { moduleResolution: ts.ModuleResolutionKind.Bundler };
  const cached = configurations.get(config);
  if (cached) return cached;
  const parsed = ts.getParsedCommandLineOfConfigFile(
    config,
    {},
    {
      ...ts.sys,
      onUnRecoverableConfigFileDiagnostic: (diagnostic) => {
        throw new Error(ts.flattenDiagnosticMessageText(diagnostic.messageText, "\n"));
      },
    },
  );
  if (!parsed) throw new Error(`Unable to parse ${config}`);
  configurations.set(config, parsed.options);
  return parsed.options;
}

for (const file of files) {
  if (!/\.(?:[cm]?[jt]s|[jt]sx)$/.test(file)) continue;
  const absolute = resolve(root, file);
  const source = ts.createSourceFile(
    absolute,
    readFileSync(absolute, "utf8"),
    ts.ScriptTarget.Latest,
  );
  for (const statement of source.statements) {
    const line = source.getLineAndCharacterOfPosition(statement.getStart(source)).line + 1;
    if (
      ts.isExportDeclaration(statement) &&
      statement.moduleSpecifier &&
      ts.isStringLiteral(statement.moduleSpecifier)
    ) {
      const specifier = statement.moduleSpecifier.text;
      const module = ts.resolveModuleName(
        specifier,
        absolute,
        compilerOptions(absolute),
        ts.sys,
      ).resolvedModule;
      const target = module
        ? relative(root, module.resolvedFileName).replaceAll("\\", "/")
        : undefined;
      records.push({
        file,
        line,
        name: statement.exportClause?.getText(source) ?? "*",
        kind: "re-export",
        target,
      });
    }
    if (!ts.isExportAssignment(statement) || statement.isExportEquals) continue;
    if (ts.isObjectLiteralExpression(statement.expression)) {
      for (const property of statement.expression.properties) {
        if (!ts.isPropertyAssignment(property)) continue;
        const name = property.name.getText(source);
        const propertyLine =
          source.getLineAndCharacterOfPosition(property.getStart(source)).line + 1;
        records.push({ file, line: propertyLine, name, kind: "default export property" });
        if (
          basename(file).startsWith("postcss.config.") &&
          name === "plugins" &&
          ts.isObjectLiteralExpression(property.initializer)
        ) {
          for (const plugin of property.initializer.properties) {
            if (
              ts.isPropertyAssignment(plugin) &&
              (ts.isStringLiteral(plugin.name) || ts.isIdentifier(plugin.name))
            ) {
              records.push({
                file,
                line: propertyLine,
                name: plugin.name.text,
                kind: "PostCSS plugin",
              });
            }
          }
        }
      }
    } else if (
      !ts.isFunctionExpression(statement.expression) &&
      !ts.isArrowFunction(statement.expression)
    ) {
      records.push({ file, line, name: "default", kind: "default export" });
    }
  }
}
console.log(JSON.stringify(records));
