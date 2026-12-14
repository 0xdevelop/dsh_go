import { builtinModules, createRequire } from "node:module";
import { chmod, copyFile, cp, lstat, mkdir, readFile, readdir, realpath, rename, rm, writeFile } from "node:fs/promises";
import { basename, dirname, join, relative, resolve, sep } from "node:path";

type DGPackageManifest = {
  name?: string;
  version?: string;
  dependencies?: Record<string, string>;
  optionalDependencies?: Record<string, string>;
  peerDependencies?: Record<string, string>;
  peerDependenciesMeta?: Record<string, { optional?: boolean }>;
  workspaces?: string[];
};

type DGDependency = {
  name: string;
  fromDirectory: string;
  optional: boolean;
};

const dgRuntimePackage = "@deepseek-ai/dsh";
const dgWebBundles = ["@deepseek-ai/dsh-base", "@deepseek-ai/dsh-web-app"];
const dgNodeVersion = "v24.22.3";
const dgNodeBuiltins = new Set(builtinModules.map(name => name.startsWith("node:") ? name.slice(5) : name));

function dgArgument(name: string): string {
  const index = process.argv.indexOf(name);
  const value = index >= 0 ? process.argv[index + 1] : undefined;
  if (value === undefined || value.startsWith("--")) throw new Error(`missing ${name}`);
  return resolve(value);
}

async function dgExists(path: string): Promise<boolean> {
  try {
    await lstat(path);
    return true;
  } catch (error) {
    return (error as NodeJS.ErrnoException).code === "ENOENT" ? false : Promise.reject(error);
  }
}

async function dgReadManifest(path: string): Promise<DGPackageManifest> {
  return JSON.parse(await readFile(path, "utf8")) as DGPackageManifest;
}

const dgSkippedDirectories = new Set([
  "node_modules",
  ".git",
  "test",
  "tests",
  "__tests__",
  "__mocks__",
  "example",
  "examples",
  "benchmark",
  "benchmarks",
  ".github",
]);

function dgRuntimeJunk(local: string): boolean {
  const segments = local.split(sep);
  if (segments.some(segment => dgSkippedDirectories.has(segment) || segment.startsWith("._"))) return true;
  const base = (segments[segments.length - 1] ?? "").toLowerCase();
  if (base.endsWith(".d.ts") || base.endsWith(".map") || base.endsWith(".tsbuildinfo") || base.endsWith(".pdb") || base.endsWith(".md") || base.endsWith(".ts") || base.endsWith(".tsx") || base.endsWith(".cc") || base.endsWith(".cpp") || base.endsWith(".c") || base.endsWith(".h") || base.endsWith(".hpp") || base.endsWith(".gyp") || base.endsWith(".gypi")) return true;
  const prebuilds = segments.indexOf("prebuilds");
  const platform = prebuilds >= 0 ? segments[prebuilds + 1] : undefined;
  return platform !== undefined && platform !== `${process.platform}-${process.arch}`;
}

function dgCopyPackageFilter(source: string): (path: string) => boolean {
  return path => {
    const local = relative(source, path);
    if (local === "") return true;
    return !dgRuntimeJunk(local);
  };
}

function dgResolvePackageDir(fromDirectory: string, name: string, workspaceIndex: Map<string, string>): string | undefined {
  const workspace = workspaceIndex.get(name);
  if (workspace !== undefined) return workspace;
  try {
    return dirname(createRequire(join(fromDirectory, "package.json")).resolve(`${name}/package.json`));
  } catch {
    return undefined;
  }
}

function dgProductionDependencies(manifest: DGPackageManifest, fromDirectory: string): DGDependency[] {
  const optional = new Set(Object.keys(manifest.optionalDependencies ?? {}));
  const peers = manifest.peerDependencies ?? {};
  const peerMeta = manifest.peerDependenciesMeta ?? {};
  const names = [
    ...Object.keys(manifest.dependencies ?? {}),
    ...optional,
    ...Object.keys(peers),
  ];
  const seen = new Set<string>();
  const result: DGDependency[] = [];
  for (const name of names) {
    if (seen.has(name)) continue;
    seen.add(name);
    result.push({
      name,
      fromDirectory,
      optional: optional.has(name) || peerMeta[name]?.optional === true,
    });
  }
  return result;
}

async function dgCopyPackage(source: string, destination: string): Promise<void> {
  await mkdir(dirname(destination), { recursive: true });
  await cp(source, destination, {
    recursive: true,
    dereference: true,
    filter: dgCopyPackageFilter(source),
  });
}

async function dgWorkspaceIndex(upstream: string): Promise<Map<string, string>> {
  const index = new Map<string, string>();
  const rootManifest = await dgReadManifest(join(upstream, "package.json"));
  for (const workspace of rootManifest.workspaces ?? []) {
    const glob = new Bun.Glob(`${workspace}/package.json`);
    for await (const manifestPath of glob.scan({ cwd: upstream, absolute: true, onlyFiles: true })) {
      const manifest = await dgReadManifest(manifestPath);
      if (manifest.name !== undefined) index.set(manifest.name, dirname(manifestPath));
    }
  }
  return index;
}

function dgPackageName(specifier: string): string | undefined {
  if (specifier.startsWith(".") || specifier.startsWith("/") || specifier.startsWith("node:") || specifier.startsWith("file:") || specifier.startsWith("bun:") || specifier.startsWith("data:")) return undefined;
  const body = specifier.startsWith("@") ? specifier.split("/").slice(0, 2).join("/") : specifier.split("/")[0];
  if (body === undefined || dgNodeBuiltins.has(body) || !/^(?:@[a-z0-9][a-z0-9._-]*\/)?[a-z0-9][a-z0-9._-]*$/i.test(body)) return undefined;
  return body;
}

function dgSpecifierNames(source: string): string[] {
  const names = new Set<string>();
  const pattern = /(?:from\s+|import\s+|import\(\s*|require\(\s*)["']([^"']+)["']/g;
  for (const match of source.matchAll(pattern)) {
    const name = match[1] === undefined ? undefined : dgPackageName(match[1]);
    if (name !== undefined) names.add(name);
  }
  return [...names];
}

function dgPatchNames(source: string): string[] {
  const names = new Set<string>();
  const pattern = /name:\s*["']?(@[^"'\s#]+)/g;
  for (const match of source.matchAll(pattern)) {
    const name = match[1] === undefined ? undefined : dgPackageName(match[1]);
    if (name !== undefined) names.add(name);
  }
  return [...names];
}

async function dgCollectTextNames(directory: string, accept: (name: string) => boolean, readNames: (source: string) => string[]): Promise<string[]> {
  const names = new Set<string>();
  const visit = async (current: string): Promise<void> => {
    let entries;
    try {
      entries = await readdir(current, { withFileTypes: true });
    } catch {
      return;
    }
    for (const entry of entries) {
      if (entry.name.startsWith("._") || entry.name === "types" || dgSkippedDirectories.has(entry.name)) continue;
      const path = join(current, entry.name);
      if (entry.isDirectory()) {
        await visit(path);
        continue;
      }
      if (!entry.isFile() || !accept(entry.name.toLowerCase())) continue;
      for (const name of readNames(await readFile(path, "utf8"))) names.add(name);
    }
  };
  await visit(directory);
  return [...names];
}

async function dgPackageNeeds(directory: string): Promise<DGDependency[]> {
  const manifest = await dgReadManifest(join(directory, "package.json"));
  const needs = dgProductionDependencies(manifest, directory);
  if (!manifest.name?.startsWith("@deepseek-ai/")) return needs;
  const seen = new Set(needs.map(item => item.name));
  const libDir = join(directory, "lib");
  const imported = await dgCollectTextNames(libDir, name => name.endsWith(".js") || name.endsWith(".mjs") || name.endsWith(".cjs"), dgSpecifierNames);
  const patched = await dgCollectTextNames(directory, name => name.endsWith(".yml") || name.endsWith(".yaml"), dgPatchNames);
  for (const name of [...imported, ...patched]) {
    if (seen.has(name)) continue;
    seen.add(name);
    needs.push({ name, fromDirectory: directory, optional: true });
  }
  return needs;
}

async function dgAssembleRuntime(upstream: string, runtimeDir: string): Promise<number> {
  const workspaceIndex = await dgWorkspaceIndex(upstream);
  const rootDirectory = workspaceIndex.get(dgRuntimePackage);
  if (rootDirectory === undefined) throw new Error(`${dgRuntimePackage} is not a workspace package`);
  await rm(runtimeDir, { recursive: true, force: true });
  await dgCopyPackage(await realpath(rootDirectory), runtimeDir);

  const installed = new Map<string, string>();
  const rootReal = await realpath(rootDirectory);
  installed.set(dgRuntimePackage, rootReal);
  const entryImports = await dgCollectTextNames(
    join(rootDirectory, "lib"),
    name => name.endsWith(".js") || name.endsWith(".mjs") || name.endsWith(".cjs"),
    dgSpecifierNames,
  );
  const queue = [
    ...entryImports.map(name => ({ name, fromDirectory: rootDirectory, optional: false })),
    ...dgWebBundles.map(name => ({ name, fromDirectory: rootDirectory, optional: false })),
  ];
  for (let index = 0; index < queue.length; index += 1) {
    const dependency = queue[index];
    if (dependency === undefined || installed.has(dependency.name)) continue;
    const resolved = dgResolvePackageDir(dependency.fromDirectory, dependency.name, workspaceIndex);
    if (resolved === undefined) {
      if (dependency.optional) continue;
      throw new Error(`${dependency.name} required by ${dependency.fromDirectory} is not installed`);
    }
    const source = await realpath(resolved);
    installed.set(dependency.name, source);
    if (source !== rootReal) {
      await dgCopyPackage(source, join(runtimeDir, "node_modules", ...dependency.name.split("/")));
    }
    queue.push(...await dgPackageNeeds(source));
  }
  return installed.size;
}

function dgNodeArchive(): { folder: string; archive: string; binary: string } {
  const platform = process.platform === "win32" ? "win" : process.platform;
  const folder = `node-${dgNodeVersion}-${platform}-${process.arch}`;
  const binary = process.platform === "win32" ? "node.exe" : "node";
  const archive = process.platform === "win32" ? `${folder}.zip` : `${folder}.tar.gz`;
  return { folder, archive, binary };
}

async function dgOfficialNode(runtimeDir: string): Promise<string> {
  const dist = dgNodeArchive();
  const cacheDir = join(dirname(runtimeDir), "dg-node-official");
  const cached = join(cacheDir, dist.binary);
  if (await dgExists(cached)) {
    const version = await dgCapture(cached, ["--version"]);
    if (version === dgNodeVersion) return cached;
  }
  if (process.platform === "win32") throw new Error("official Node zip extraction is not implemented");
  const url = `https://nodejs.org/dist/${dgNodeVersion}/${dist.archive}`;
  await mkdir(cacheDir, { recursive: true });
  const archivePath = join(cacheDir, dist.archive);
  const download = Bun.spawn(["curl", "-fL", "--retry", "3", "--retry-delay", "2", "-o", archivePath, url], { stdout: "inherit", stderr: "inherit" });
  if (await download.exited !== 0) throw new Error(`download ${url} failed`);
  const extract = Bun.spawn(["tar", "-xOf", archivePath, `${dist.folder}/bin/${dist.binary}`], { stdout: "pipe", stderr: "inherit" });
  const bytes = new Uint8Array(await new Response(extract.stdout).arrayBuffer());
  const status = await extract.exited;
  if (status !== 0 || bytes.byteLength < 1000) throw new Error(`extract official Node ${dist.binary} failed`);
  await writeFile(cached, bytes);
  await chmod(cached, 0o755);
  const version = await dgCapture(cached, ["--version"]);
  if (version !== dgNodeVersion) throw new Error(`official Node version ${version} != ${dgNodeVersion}`);
  return cached;
}

async function dgRejectSymlinks(directory: string): Promise<void> {
  for (const entry of await readdir(directory, { withFileTypes: true })) {
    const path = join(directory, entry.name);
    if (entry.isSymbolicLink()) {
      throw new Error(`runtime closure contains unexpected symlink ${path} -> ${await realpath(path)}`);
    }
    if (entry.isDirectory()) await dgRejectSymlinks(path);
  }
}

async function dgCapture(command: string, args: string[]): Promise<string> {
  const process = Bun.spawn([command, ...args], { stdout: "pipe", stderr: "inherit" });
  const output = await new Response(process.stdout).text();
  const status = await process.exited;
  if (status !== 0) throw new Error(`${command} ${args.join(" ")} failed with ${status}`);
  return output.trim();
}

async function dgMain(): Promise<void> {
  const upstream = dgArgument("--upstream");
  const runtimeDir = dgArgument("--runtime");
  const output = dgArgument("--output");
  const copied = await dgAssembleRuntime(upstream, runtimeDir);
  const entry = join(runtimeDir, "lib", "bin.js");
  if (!(await dgExists(entry))) throw new Error(`DSH CLI entry is missing at ${entry}`);
  await dgRejectSymlinks(runtimeDir);

  const node = await dgOfficialNode(runtimeDir);
  const nodeDestination = join(runtimeDir, "bin", process.platform === "win32" ? "node.exe" : "node");
  await mkdir(dirname(nodeDestination), { recursive: true });
  await copyFile(node, nodeDestination);
  if (process.platform !== "win32") await chmod(nodeDestination, 0o755);

  const upstreamCommit = await dgCapture("git", ["-C", upstream, "rev-parse", "HEAD"]);
  const nodeVersion = await dgCapture(node, ["--version"]);
  const manifest = await dgReadManifest(join(upstream, "package.json"));
  await writeFile(join(runtimeDir, "dg_manifest.json"), `${JSON.stringify({
    format: 1,
    upstream: "deepseek-ai/deepseek-harness",
    upstreamVersion: manifest.version,
    upstreamCommit,
    platform: process.platform,
    arch: process.arch,
    nodeVersion,
  }, null, 2)}\n`);

  await mkdir(dirname(output), { recursive: true });
  const tarBall = join(dirname(runtimeDir), `dg_dsh_runtime.${process.pid}.tar`);
  await rm(tarBall, { force: true });
  await rm(`${tarBall}.gz`, { force: true });
  const tar = Bun.spawn([
    "tar",
    "-cf",
    tarBall,
    "--exclude=*.map",
    "-C",
    runtimeDir,
    ".",
  ], { stdout: "inherit", stderr: "inherit" });
  const status = await tar.exited;
  if (status !== 0) throw new Error(`tar failed with ${status}`);
  await dgCapture("gzip", ["-9", tarBall]);
  await dgCapture("gzip", ["-t", `${tarBall}.gz`]);
  await dgCapture("tar", ["-tzf", `${tarBall}.gz`]);
  await rename(`${tarBall}.gz`, output);
  const archiveSize = (await lstat(output)).size;
  console.log(`DG runtime archive: ${basename(output)} (${archiveSize} bytes, ${copied} package(s))`);
}

await dgMain();
