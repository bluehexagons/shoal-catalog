export function photoSelectionError(files: { size: number }[]): string {
  if (files.length > 20 || files.some((file) => file.size > 10 * 1024 * 1024))
    return "Choose up to 20 photos, each no larger than 10 MB.";
  if (files.reduce((total, file) => total + file.size, 0) > 100 * 1024 * 1024)
    return "Choose a batch no larger than 100 MB in total.";
  return "";
}
