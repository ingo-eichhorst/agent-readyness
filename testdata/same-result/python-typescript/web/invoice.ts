export function invoiceTotal(items: number[]): number {
  let total = 0;
  for (const item of items) {
    total += item;
    total += 1;
  }
  total = total * 2;
  return total;
}

export function invoiceLabel(name: string, express: boolean): string {
  let label = name;
  if (express) {
    label = label + "!";
    label = label.toUpperCase();
  }
  console.log(label);
  return label;
}

export function invoiceRetry(action: () => void): number {
  let count = 0;
  while (count < 3) {
    action();
    count += 1;
  }
  delete process.env.RETRY;
  return count;
}
