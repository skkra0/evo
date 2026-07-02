import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export const cn = (...inputs: ClassValue[]) => twMerge(clsx(inputs));

export const fmt = (n: number | undefined, digits = 1): string =>
  n === undefined ? "–" : Number.isInteger(n) ? String(n) : n.toFixed(digits);
