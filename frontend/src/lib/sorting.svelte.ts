// The column a table's rows are sorted by, chosen by a click on its head
// and kept on this Mac as the sidebar's state is, so the page opens as it
// was left, see lib/table.ts. A page has one, which its tabs and its
// lists share.

import { shows } from "./shows";
import { keptSort, nextSort, sortOn, type Column, type Sort } from "./table";

export class Sorting {
  private readonly name: string;
  private readonly kept: string;
  private chosen: Sort;

  // name is the page's, and start how its rows are sorted before a head
  // is clicked.
  constructor(name: string, start: Sort) {
    this.name = name;
    this.kept = `${name}-sort`;
    this.chosen = $state(keptSort(localStorage.getItem(this.kept)) ?? start);
  }

  // The sort of a table of these columns, start the one it falls to when
  // it has no column of the one chosen.
  on<R>(columns: Column<R>[], start?: string): Sort {
    return sortOn(columns, this.chosen, start);
  }

  by<R>(c: Column<R>, now: Sort) {
    this.chosen = nextSort(now, c);
    localStorage.setItem(this.kept, JSON.stringify(this.chosen));
    shows(`${this.name} sorted by`, `${this.chosen.key}, ${this.chosen.down ? "down" : "up"}`);
  }
}
