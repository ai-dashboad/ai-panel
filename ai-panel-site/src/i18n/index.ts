import { en, type Dict } from './en';
import { zh } from './zh';

export const dicts: Record<'en' | 'zh', Dict> = { en, zh };
export type Lang = keyof typeof dicts;
export const t = (lang: Lang): Dict => dicts[lang];
