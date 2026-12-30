// Classes for shadcn tables. On a narrow screen each row becomes a block, with
// the column name (data-label) above each value.
export const stacked = {
  card: 'mb-4 gap-0 overflow-hidden py-0',
  table: 'max-[720px]:block',
  header: 'bg-muted max-[720px]:hidden',
  head: 'px-3.5',
  body: 'max-[720px]:block',
  row: 'max-[720px]:block max-[720px]:py-2',
  cell: 'px-3.5 py-3 align-top whitespace-normal max-[720px]:block max-[720px]:py-1 max-[720px]:before:block max-[720px]:before:text-xs max-[720px]:before:tracking-wide max-[720px]:before:text-muted-foreground max-[720px]:before:uppercase max-[720px]:before:content-[attr(data-label)]',
}
export const sub = 'text-sm text-muted-foreground'
export const titleLink = 'font-semibold text-foreground no-underline hover:underline'
