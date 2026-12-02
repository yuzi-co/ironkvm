import type { PickedFile } from './file-paths.ts';

export type Dropped = { files: PickedFile<File>[]; emptyDirs: string[] };

function readEntries(reader: FileSystemDirectoryReader): Promise<FileSystemEntry[]> {
  return new Promise((resolve, reject) => reader.readEntries(resolve, reject));
}

function readFile(entry: FileSystemFileEntry): Promise<File> {
  return new Promise((resolve, reject) => entry.file(resolve, reject));
}

// dropEntries takes the entries out of a drop. The browser empties the data
// transfer once the event handler returns, so this runs before any await.
export function dropEntries(data: DataTransfer): FileSystemEntry[] {
  return Array.from(data.items)
    .map((item) => item.webkitGetAsEntry())
    .filter((entry): entry is FileSystemEntry => entry !== null);
}

// walkEntries lists every file below the entries, with its path.
export async function walkEntries(entries: FileSystemEntry[]): Promise<Dropped> {
  const dropped: Dropped = { files: [], emptyDirs: [] };

  async function walk(entry: FileSystemEntry, parent: string) {
    const path = parent ? `${parent}/${entry.name}` : entry.name;
    if (entry.isFile) {
      dropped.files.push({ path, file: await readFile(entry as FileSystemFileEntry) });
      return;
    }

    const reader = (entry as FileSystemDirectoryEntry).createReader();
    const children: FileSystemEntry[] = [];
    // A reader hands its entries out in batches, and an empty one ends them.
    for (;;) {
      const batch = await readEntries(reader);
      if (batch.length === 0) break;
      children.push(...batch);
    }
    if (children.length === 0) dropped.emptyDirs.push(path);
    for (const child of children) await walk(child, path);
  }

  for (const entry of entries) await walk(entry, '');
  return dropped;
}
