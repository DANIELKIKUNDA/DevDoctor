export function total(values: number[]): number {
  return values.reduce((sum, value) => sum + value, 0);
}

export const sampleTotal: number = total([10, 20, 30]);
