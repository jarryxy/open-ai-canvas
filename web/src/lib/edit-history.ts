export type EditHistory<T> = { past: T[]; present: T; future: T[] };

export function appendEditHistory<T>(history: EditHistory<T>, next: T): EditHistory<T> {
    return { past: [...history.past.slice(-49), history.present], present: next, future: [] };
}

export function travelEditHistory<T>(history: EditHistory<T>, direction: "undo" | "redo"): EditHistory<T> {
    if (direction === "undo") return history.past.length ? { past: history.past.slice(0, -1), present: history.past.at(-1)!, future: [history.present, ...history.future] } : history;
    return history.future.length ? { past: [...history.past, history.present], present: history.future[0], future: history.future.slice(1) } : history;
}
