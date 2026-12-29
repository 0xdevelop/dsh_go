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

function dgProductionDependencies(manifest: DGPackageManifest): DGDependency[] {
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
  const needs = dgProductionDependencies(manifest);
  if (!manifest.name?.startsWith("@deepseek-ai/")) return needs;
  const seen = new Set(needs.map(item => item.name));
  const libDir = join(directory, "lib");
  const imported = await dgCollectTextNames(libDir, name => name.endsWith(".js") || name.endsWith(".mjs") || name.endsWith(".cjs"), dgSpecifierNames);
  const patched = await dgCollectTextNames(directory, name => name.endsWith(".yml") || name.endsWith(".yaml"), dgPatchNames);
  for (const name of [...imported, ...patched]) {
    if (seen.has(name)) continue;
    seen.add(name);
    needs.push({ name, optional: true });
  }
  return needs;
}

async function dgAssembleRuntime(upstream: string, runtimeDir: string): Promise<number> {
  const workspaceIndex = await dgWorkspaceIndex(upstream);
  const rootDirectory = workspaceIndex.get(dgRuntimePackage);
  if (rootDirectory === undefined) throw new Error(`${dgRuntimePackage} is not a workspace package`);
  await rm(runtimeDir, { recursive: true, force: true });
  const rootReal = await realpath(rootDirectory);
  await dgCopyPackage(rootReal, runtimeDir);

  const installed = new Map<string, string>();
  const queue = [{ source: rootReal, destination: runtimeDir }];
  const entryImports = await dgCollectTextNames(
    join(rootDirectory, "lib"),
    name => name.endsWith(".js") || name.endsWith(".mjs") || name.endsWith(".cjs"),
    dgSpecifierNames,
  );
  const entryNeeds = [...new Set([...entryImports, ...dgWebBundles])].map(name => ({ name, optional: false }));
  for (const owner of queue) {
    const needs = owner.destination === runtimeDir ? entryNeeds : await dgPackageNeeds(owner.source);
    const lookup = createRequire(join(owner.destination, "package.json"));
    for (const { name, optional } of needs) {
      const resolved = dgResolvePackageDir(owner.source, name, workspaceIndex);
      if (resolved === undefined) {
        if (optional) continue;
        throw new Error(`${name} required by ${owner.source} is not installed`);
      }
      const source = await realpath(resolved);
      if (source === rootReal) continue;

      // 只复用调用方能找到且来源一致的包；冲突版本放在调用方下。
      const visible = lookup.resolve.paths(`${name}/package.json`)?.map(dir => join(dir, name)).find(path => installed.has(path));
      if (visible !== undefined && installed.get(visible) === source) continue;
      const destination = join(visible === undefined ? runtimeDir : owner.destination, "node_modules", name);
      if (installed.has(destination)) throw new Error(`incompatible dependencies at ${destination}`);
      await dgCopyPackage(source, destination);
      installed.set(destination, source);
      queue.push({ source, destination });
    }
  }
  return installed.size + 1;
}

// https://nodejs.org/dist/v24.22.3/SHASUMS256.txt
const dgNodeSHA256: Record<string, string> = {
  "node-v24.22.3-darwin-arm64.tar.gz": "ff6e17d4874b76d272212b908cc020d6e815fba5a6c7eaaa06add725840307fd",
  "node-v24.22.3-darwin-x64.tar.gz": "977614af0504c81045e7fd85596dbca0e5f951b96681516dadafedcca8c447f7",
  "node-v24.22.3-linux-arm64.tar.gz": "261af2af250dfd7e9f25cf151d1b2713a0adf8f10a9ad116c4947f68627affe8",
  "node-v24.22.3-linux-x64.tar.gz": "061ec3e3062115705b56b51fa9cc330ab50d34b6969387d4e4b1a50c6809acc2",
  "win-arm64/node.exe": "172e320db179ce416fc012b96b9917dacfb442beb081de57c4deaed7b5a24644",
  "win-x64/node.exe": "86fc4785327db5f5c7558dc6156c543b433c313e813a222e088086222ab4afa6",
};

async function dgOfficialNode(runtimeDir: string): Promise<void> {
  const windows = process.platform === "win32";
  const folder = `node-${dgNodeVersion}-${process.platform}-${process.arch}`;
  const asset = windows ? `win-${process.arch}/node.exe` : `${folder}.tar.gz`;
  const digest = dgNodeSHA256[asset];
  if (!digest) throw new Error(`missing official Node checksum for ${asset}`);
  const url = `https://nodejs.org/dist/${dgNodeVersion}/${asset}`;
  const cacheDir = join(dirname(runtimeDir), "dg-node-official");
  await mkdir(cacheDir, { recursive: true });
  const downloadPath = join(cacheDir, basename(asset));
  await dgCapture("curl", ["-fsSL", "--retry", "3", "--retry-delay", "2", "-o", downloadPath, url]);
  const hash = new Bun.CryptoHasher("sha256");
  for await (const chunk of Bun.file(downloadPath).stream()) hash.update(chunk);
  if (hash.digest("hex") !== digest) throw new Error(`official Node checksum mismatch for ${asset}`);

  const binary = join(runtimeDir, "bin", windows ? "node.exe" : "node");
  await mkdir(dirname(binary), { recursive: true });
  if (windows) {
    await copyFile(downloadPath, binary);
  } else {
    await dgCapture("tar", ["-xzf", downloadPath, "-C", runtimeDir, "--strip-components=1", `${folder}/bin/node`]);
    await chmod(binary, 0o755);
  }
  const version = await dgCapture(binary, ["--version"]);
  if (version !== dgNodeVersion) throw new Error(`official Node version ${version} != ${dgNodeVersion}`);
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

async function dgFindRuntimePackage(runtimeDir: string, name: string): Promise<string | undefined> {
  const direct = join(runtimeDir, "node_modules", name);
  if (await dgExists(join(direct, "package.json"))) return direct;
  return undefined;
}

async function dgInstallNativeHelpers(upstream: string, runtimeDir: string): Promise<void> {
  if (process.platform !== "darwin" && process.platform !== "win32") return;
  const packageName = process.platform === "darwin" ? "@deepseek-ai/dsh-cua-macos" : "@deepseek-ai/dsh-cua-windows";
  const packageDir = await dgFindRuntimePackage(runtimeDir, packageName);
  if (packageDir === undefined) throw new Error(`${packageName} is missing from the runtime`);
  const prepared = join(packageDir, "native", ".build", "prepared", process.arch);
  const selectionPath = join(prepared, "selection.json");
  if (!(await dgExists(selectionPath))) throw new Error(`Computer Use helper selection is missing at ${selectionPath}`);
  const selection = JSON.parse(await readFile(selectionPath, "utf8")) as { variant?: string; generation?: string };
  if (selection.variant === "skipped") throw new Error("Computer Use helper build was skipped");
  if (typeof selection.generation !== "string" || !/^[a-f0-9]{64}$/.test(selection.generation)) {
    throw new Error(`Computer Use helper selection is invalid at ${selectionPath}`);
  }
  const generationDir = join(prepared, selection.generation);
  if (process.platform === "darwin") {
    const destination = join(packageDir, "native", "bin", `darwin-${process.arch}`);
    await rm(destination, { recursive: true, force: true });
    await mkdir(destination, { recursive: true });
    await cp(join(prepared, "current.json"), join(destination, "current.json"));
    await cp(generationDir, join(destination, selection.generation), { recursive: true });
    const installed = join(destination, selection.generation);
    const releaseApp = join(installed, "DSH Computer Use.app");
    const devApp = join(installed, "DSH Computer Use Dev.app");
    if (!(await dgExists(releaseApp)) && await dgExists(devApp)) await rename(devApp, releaseApp);
    const executable = join(releaseApp, "Contents", "MacOS", "dsh-cua-native");
    if (!(await dgExists(executable))) throw new Error(`Computer Use helper executable is missing at ${executable}`);
  } else {
    const destination = join(packageDir, "native", "bin", `win-${process.arch}`);
    await rm(destination, { recursive: true, force: true });
    await mkdir(destination, { recursive: true });
    await cp(generationDir, destination, { recursive: true });
    if (!(await dgExists(join(destination, "dsh-cua-windows.exe")))) {
      throw new Error("Computer Use helper is missing dsh-cua-windows.exe");
    }
    // 源码构建把窗口捕获 helper 写在 app-cast 包内，安装包要从 CUA 目录读取。
    const castSource = join(upstream, "packages", "computer-use", "app-cast", "native", "bin", `win32-${process.arch}`);
    const castHelper = join(castSource, "dsh-app-cast-helper.exe");
    if (!(await dgExists(castHelper))) {
      await dgCapture("corepack", ["pnpm", "--dir", join(upstream, "packages", "computer-use", "app-cast"), "run", "build:native"]);
    }
    if (!(await dgExists(castHelper))) throw new Error(`Computer Use helper is missing ${castHelper}`);
    for (const name of ["dsh-app-cast-helper.exe", "dsh-app-cast-helper.json", "dsh-app-cast-helper.LICENSE"]) {
      const source = join(castSource, name);
      if (await dgExists(source)) await copyFile(source, join(destination, name));
    }
    if (!(await dgExists(join(destination, "dsh-app-cast-helper.exe")))) {
      throw new Error("Computer Use helper is missing dsh-app-cast-helper.exe");
    }
  }
  await rm(join(packageDir, "native", ".build"), { recursive: true, force: true });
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
  await dgInstallNativeHelpers(upstream, runtimeDir);
  const entry = join(runtimeDir, "lib", "bin.js");
  if (!(await dgExists(entry))) throw new Error(`DSH CLI entry is missing at ${entry}`);
  await dgRejectSymlinks(runtimeDir);

  await dgOfficialNode(runtimeDir);
  const upstreamCommit = await dgCapture("git", ["-C", upstream, "rev-parse", "HEAD"]);
  const manifest = await dgReadManifest(join(upstream, "package.json"));
  await writeFile(join(runtimeDir, "dg_manifest.json"), `${JSON.stringify({
    format: 1,
    upstream: "deepseek-ai/deepseek-harness",
    upstreamVersion: manifest.version,
    upstreamCommit,
    platform: process.platform,
    arch: process.arch,
    nodeVersion: dgNodeVersion,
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
