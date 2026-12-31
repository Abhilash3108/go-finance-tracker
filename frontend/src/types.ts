// Shared TypeScript types used across the app.

export interface User { id: number; email: string; }
export interface Category { id: number; name: string; }
export interface Expense {
    id: number;
    amount: number;
    description: string;
    categoryId: number;
    categoryName?: string;
    createdAt?: string;
}
export interface CategoryPercentage {
    categoryName: string;
    totalAmount:  number;
    percentage:   number;
}

export interface MonthlySummary {
    month:       string;   // "YYYY-MM-DD" (first day of month from date_trunc)
    totalAmount: number;
}

export interface CategoryMonthly {
    month: string;   // "YYYY-MM-DD" first day of month
    total: number;
}

export interface CategoryBreakdown {
    categoryId:   number;
    categoryName: string;
    allTimeTotal: number;
    monthly:      CategoryMonthly[];
}

export interface SpendingGroup {
    id:          number;
    name:        string;
    categoryIds: number[];
}

/** What the Overview leaves out of its reports. */
export interface Exclusions {
    groupIds:    number[];
    categoryIds: number[];
}

/** Actions available to the SpendingView. */
export interface SpendingActions {
    fetchCategoryBreakdown: (categoryIds: number[], from: string, to: string) => Promise<CategoryBreakdown[]>;
    fetchGroups:            ()                                                 => Promise<SpendingGroup[]>;
    saveGroup:              (name: string, categoryIds: number[])              => Promise<SpendingGroup | null>;
    deleteGroup:            (id: number)                                       => Promise<void>;
}

export type TabName = 'add' | 'categories' | 'viewer' | 'dashboard' | 'recurring' | 'spending';
export const TABS: TabName[] = ['dashboard', 'add', 'categories', 'viewer', 'recurring', 'spending'];

// ---------------------------------------------------------------------------
// Action interfaces — typed contracts injected into views from Dashboard.
// Views depend on these shapes, never on the network layer directly.
// ---------------------------------------------------------------------------

export interface NewExpense {
    amount: number;
    description: string;
    categoryId: number;
    date?: string;   // 'YYYY-MM-DD'; omitted = today (server time)
}

/** Actions available to the AddExpense view. */
export interface ExpenseActions {
    addExpense: (payload: NewExpense) => Promise<boolean>;
}

/** Actions available to the Categories view. */
export interface CategoryActions {
    addCategory:      (name: string)                  => Promise<boolean>;
    updateCategory:   (id: number, name: string)      => Promise<boolean>;
    deleteCategories: (ids: number[])                 => Promise<void>;
}

export interface UpdateExpensePayload {
    amount: number;
    description: string;
    categoryId: number;
    date?: string;   // 'YYYY-MM-DD'; omitted = keep the current date
}

/** Rows per page in the expense list. */
export const EXPENSE_PAGE_SIZE = 50;

/** Which page of expenses to load. */
export interface ExpenseQuery {
    month:      string;         // 'all' or 'YYYY-MM'
    categoryId: number | null;  // null = every category
    page:       number;         // 0-based
}

/** One page of expenses plus the size of the whole filtered set. */
export interface ExpensePage {
    rows:        Expense[];
    total:       number;  // expenses matching the filters, across all pages
    totalAmount: number;  // their summed amount
}

/** Actions available to the ExpenseViewer view. */
export interface ExpenseViewerActions {
    fetchExpensePage: (query: ExpenseQuery) => Promise<ExpensePage | null>;
    updateExpense:    (id: number, payload: UpdateExpensePayload) => Promise<boolean>;
    deleteExpenses:   (ids: number[]) => Promise<void>;
}

export interface RecurringSummary {
    count: number;
    total: number;
}

export interface RecurringExpense {
    id:           number;
    amount:       number;
    description:  string;
    categoryId:   number;
    categoryName?: string;
}

export interface NewRecurringExpense {
    amount:      number;
    description: string;
    categoryId:  number;
}

export interface DumpResult {
    added:    number;
    warnings: number[]; // recurring IDs that already had an expense this month
}

/** Actions available to the RecurringView. */
export interface RecurringActions {
    addRecurring:          (payload: NewRecurringExpense)             => Promise<boolean>;
    updateRecurring:       (id: number, payload: NewRecurringExpense) => Promise<boolean>;
    deleteRecurring:       (ids: number[])                            => Promise<void>;
    dumpRecurring:         (ids: number[], date: string)              => Promise<DumpResult | null>;
    fetchRecurringSummary: ()                                         => Promise<void>;
}
