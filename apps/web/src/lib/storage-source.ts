// 开源版只有管理员配置的单一存储，这里仅提供展示用的名称标签。
export type StorageSource = {
  id?: string;
  name: string;
  driver?: string;
  bucket?: string;
  is_default?: boolean;
};

export function storageSourceLabel(source?: StorageSource | null): string {
  return source?.name ?? "";
}

export function storagePickerLabel(source?: StorageSource | null): string {
  return source?.name ?? "";
}

export function defaultUploadStorageId(items: { id: string; is_default?: boolean }[]): string {
  return items.find((item) => item.is_default)?.id ?? items[0]?.id ?? "";
}
