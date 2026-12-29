/* ToneNote 95cdb924accd12f6c476fc4a340bee9fd6238240 · ui/tone/build.mjs · see THIRD_PARTY_LICENSES */
import type * as React from "react";
export type ToneLocale = "zh" | "en" | "ja" | (string & {});
/** Semantic alert tone (`"destructive"` canonical; `"danger"` kept as backward-compatible alias). */
export type ToneAlertTone = "neutral" | "info" | "success" | "warning" | "destructive" | "danger" | "ai";
export type ToneAlertVariant = "default" | "outline" | "soft";
export interface ToneAlertProps extends Omit<React.HTMLAttributes<HTMLDivElement>, "title"> {
    tone?: ToneAlertTone;
    variant?: ToneAlertVariant;
    title?: React.ReactNode;
    icon?: React.ReactNode;
    children?: React.ReactNode;
    action?: React.ReactNode;
    dismissible?: boolean;
    /** Controlled visibility when `dismissible` is enabled. */
    open?: boolean;
    defaultOpen?: boolean;
    onOpenChange?: (open: boolean) => void;
    onDismiss?: () => void;
    /** Set `true` for dynamically injected non-destructive alerts so screen readers announce via `role="status"`. */
    live?: boolean;
    locale?: ToneLocale;
}
export declare const ToneAlert: React.ForwardRefExoticComponent<ToneAlertProps & React.RefAttributes<HTMLDivElement>>;
declare const Alert: React.ForwardRefExoticComponent<ToneAlertProps & React.RefAttributes<HTMLDivElement>>;
export type AlertTone = ToneAlertTone;
export type AlertVariant = ToneAlertVariant;
export type AlertProps = ToneAlertProps;

export type ToneBadgeTone = "neutral" | "accent" | "info" | "success" | "warning" | "destructive" | "ai";
export type ToneBadgeShape = "rounded" | "pill";
export type ToneBadgeSize = "sm" | "md";
export interface ToneBadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
    tone?: ToneBadgeTone;
    shape?: ToneBadgeShape;
    size?: ToneBadgeSize;
    /** Numeric count mode (automatically caps overflow as `${max}+`, e.g. `99+`). */
    count?: number;
    max?: number;
    /** Show a dismiss button (`onRemove` handler) turning the badge into a removable chip. */
    removable?: boolean;
    onRemove?: () => void;
    removeLabel?: string;
    locale?: ToneLocale;
    /**
     * Optical `1.5px` linear micro-icon replacing legacy status dots:
     * - Omit (`undefined`): semantic tones render their canonical `1.5px` linear icon.
     * - Pass a React element (e.g. `<Link2 />`, `<Clock />`, `<ToneSpinner />`): renders inline with your icon.
     * - Pass `null`: forces plain text without an icon.
     */
    icon?: React.ReactNode | null;
}
export declare const ToneBadge: React.ForwardRefExoticComponent<ToneBadgeProps & React.RefAttributes<HTMLSpanElement>>;
declare const Badge: React.ForwardRefExoticComponent<ToneBadgeProps & React.RefAttributes<HTMLSpanElement>>;
export type BadgeProps = ToneBadgeProps;
export type BadgeTone = ToneBadgeTone;
export type BadgeShape = ToneBadgeShape;
export type BadgeSize = ToneBadgeSize;

export interface ToneButtonGroupContextValue {
    attached: boolean;
    orientation: "horizontal" | "vertical";
    size?: ToneButtonSize;
    disabled?: boolean;
    groupId?: string;
    hoveredId?: string | null;
    setHoveredId?: (id: string | null) => void;
}
declare const ToneButtonGroupContext: React.Context<ToneButtonGroupContextValue | null>;
export type ToneButtonVariant = "primary" | "secondary" | "ghost" | "destructive" | "link" | "accent";
export type ToneButtonSize = "xs" | "sm" | "md" | "lg" | "icon" | "icon-xs" | "icon-sm" | "icon-lg";
export interface ToneButtonVariantClassOptions {
    inAttachedGroup?: boolean;
    insideFloating?: boolean;
    /** Omit button press/hover rules when styling a split-button outer shell whose segments handle interaction. */
    shellOnly?: boolean;
}
/**
 * Single source of truth for Tone UI button semantic surfaces shared by
 * `ToneButton`, `ToneSplitButton`, and `ToneStatefulButton`.
 */
declare function getToneButtonVariantClass(variant: ToneButtonVariant, options?: ToneButtonVariantClassOptions): string;
export interface ToneButtonRenderState {
    disabled: boolean;
    loading: boolean;
    variant: ToneButtonVariant;
    size: ToneButtonSize;
}
export type ToneButtonRenderProp = React.ReactElement<Record<string, unknown>> | ((props: Record<string, unknown>, state: ToneButtonRenderState) => React.ReactElement);
export interface ToneButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
    variant?: ToneButtonVariant;
    size?: ToneButtonSize;
    fullWidth?: boolean;
    loading?: boolean;
    /** Play opt-in micro-acoustic cue when `ToneSoundProvider` is enabled. */
    sound?: boolean;
    /** Optional key that animates label transitions with `ToneGlassSwap`. */
    swapKey?: string | number;
    /** @deprecated Compatibility prop kept as a no-op. */
    backdropRef?: React.RefObject<HTMLElement | null>;
    /** @deprecated Compatibility prop kept as a no-op. */
    cohesion?: boolean;
    /** Render a custom host element (e.g. `<a href="...">`, router `<Link>`, or `(props, state) => ReactElement`). */
    render?: ToneButtonRenderProp;
}
export declare const ToneButton: React.ForwardRefExoticComponent<ToneButtonProps & React.RefAttributes<HTMLButtonElement>>;
declare const Button: React.ForwardRefExoticComponent<ToneButtonProps & React.RefAttributes<HTMLButtonElement>>;
export type ButtonVariant = ToneButtonVariant;
export type ButtonSize = ToneButtonSize;
export type ButtonProps = ToneButtonProps;

export type ToneCardVariant = "default" | "subtle";
export type ToneCardRadius = "md" | "lg";
export type ToneCardDensity = "compact" | "default" | "spacious";
export interface ToneCardProps extends React.HTMLAttributes<HTMLDivElement> {
    variant?: ToneCardVariant;
    /** Concentric outer radius step (`"lg"` 16px default, `"md"` 10px for compact cards). */
    radius?: ToneCardRadius;
    /** Controls `--tone-card-p` padding scale for all child card sections. */
    density?: ToneCardDensity;
    interactive?: boolean;
}
export declare const ToneCard: React.ForwardRefExoticComponent<ToneCardProps & React.RefAttributes<HTMLDivElement>>;
declare const ToneCardHeader: React.ForwardRefExoticComponent<React.HTMLAttributes<HTMLDivElement> & React.RefAttributes<HTMLDivElement>>;
export interface ToneCardTitleProps extends React.HTMLAttributes<HTMLHeadingElement> {
    as?: "h2" | "h3" | "h4" | "div";
}
declare const ToneCardTitle: React.ForwardRefExoticComponent<ToneCardTitleProps & React.RefAttributes<HTMLHeadingElement>>;
declare const ToneCardDescription: React.ForwardRefExoticComponent<React.HTMLAttributes<HTMLParagraphElement> & React.RefAttributes<HTMLParagraphElement>>;
declare const ToneCardAction: React.ForwardRefExoticComponent<React.HTMLAttributes<HTMLDivElement> & React.RefAttributes<HTMLDivElement>>;
declare const ToneCardContent: React.ForwardRefExoticComponent<React.HTMLAttributes<HTMLDivElement> & React.RefAttributes<HTMLDivElement>>;
export interface ToneCardFooterProps extends React.HTMLAttributes<HTMLDivElement> {
    bordered?: boolean;
}
declare const ToneCardFooter: React.ForwardRefExoticComponent<ToneCardFooterProps & React.RefAttributes<HTMLDivElement>>;
declare const Card: React.ForwardRefExoticComponent<ToneCardProps & React.RefAttributes<HTMLDivElement>>;
declare const CardHeader: React.ForwardRefExoticComponent<React.HTMLAttributes<HTMLDivElement> & React.RefAttributes<HTMLDivElement>>;
declare const CardTitle: React.ForwardRefExoticComponent<ToneCardTitleProps & React.RefAttributes<HTMLHeadingElement>>;
declare const CardDescription: React.ForwardRefExoticComponent<React.HTMLAttributes<HTMLParagraphElement> & React.RefAttributes<HTMLParagraphElement>>;
declare const CardAction: React.ForwardRefExoticComponent<React.HTMLAttributes<HTMLDivElement> & React.RefAttributes<HTMLDivElement>>;
declare const CardContent: React.ForwardRefExoticComponent<React.HTMLAttributes<HTMLDivElement> & React.RefAttributes<HTMLDivElement>>;
declare const CardFooter: React.ForwardRefExoticComponent<ToneCardFooterProps & React.RefAttributes<HTMLDivElement>>;
export type CardVariant = ToneCardVariant;
export type CardRadius = ToneCardRadius;
export type CardDensity = ToneCardDensity;
export type CardProps = ToneCardProps;
export type CardTitleProps = ToneCardTitleProps;
export type CardFooterProps = ToneCardFooterProps;

export interface ToneChatMessageProps {
    role: "user" | "assistant" | "system";
    content: React.ReactNode;
    /** Optional sender display name rendered above the message. */
    author?: React.ReactNode;
    /** Optional avatar element rendered alongside the message header/bubble. */
    avatar?: React.ReactNode;
    /** Optional metadata slot (e.g. reasoning panel, tool trace) rendered above assistant content. */
    meta?: React.ReactNode;
    /** Optional citations/sources slot rendered beneath assistant content. */
    citations?: React.ReactNode;
    timestamp?: string;
    streaming?: boolean;
    /** Lifecycle status for aborted or failed generations. */
    status?: "normal" | "error" | "aborted";
    /** Optional error copy shown when `status === "error"` or provided directly. */
    error?: React.ReactNode;
    /** Optional retry/regenerate callback rendered inline in the footer/error bar. */
    onRetry?: () => void;
    actions?: React.ReactNode;
    copyText?: string;
    locale?: ToneLocale;
    className?: string;
}
export declare function ToneChatMessage({ role, content, author, avatar, meta, citations, timestamp, streaming, status, error, onRetry, actions, copyText, locale: localeProp, className, }: ToneChatMessageProps): React.JSX.Element;

export interface ToneCheckboxProps extends Omit<React.HTMLAttributes<HTMLElement>, "checked" | "defaultChecked" | "defaultValue" | "color" | "onChange" | "value" | "className" | "name" | "id" | "required" | "disabled"> {
    checked?: boolean | "indeterminate";
    defaultChecked?: boolean | "indeterminate";
    onCheckedChange?: (checked: boolean) => void;
    label?: React.ReactNode;
    description?: React.ReactNode;
    /** Physical checkbox size (`"sm"` 14px, `"md"` 16px default, `"lg"` 20px). */
    size?: "sm" | "md" | "lg";
    disabled?: boolean;
    haptic?: boolean;
    sound?: boolean;
    ariaLabel?: string;
    "aria-label"?: string;
    id?: string;
    name?: string;
    value?: string;
    required?: boolean;
    locale?: ToneLocale;
    "aria-invalid"?: React.AriaAttributes["aria-invalid"];
    "aria-describedby"?: string;
    "aria-labelledby"?: string;
    className?: string;
    labelClassName?: string;
}
export interface ToneCheckboxIndicatorProps {
    checked?: boolean | "indeterminate";
    size?: "sm" | "md" | "lg";
    invalid?: boolean;
    className?: string;
}
/**
 * Non-interactive visual checkbox indicator sharing 100% identical geometry and WCAG 3:1
 * border tokens with `ToneCheckbox`, safe to nest inside `role="option"` or `role="treeitem"` rows.
 */
declare function ToneCheckboxIndicator({ checked, size, invalid, className, }: ToneCheckboxIndicatorProps): React.JSX.Element;
export declare const ToneCheckbox: React.ForwardRefExoticComponent<ToneCheckboxProps & React.RefAttributes<HTMLButtonElement>>;
declare const Checkbox: React.ForwardRefExoticComponent<ToneCheckboxProps & React.RefAttributes<HTMLButtonElement>>;

export interface ToneCollapsibleProps {
    open?: boolean;
    defaultOpen?: boolean;
    onOpenChange?: (open: boolean) => void;
    disabled?: boolean;
    variant?: "plain" | "bordered";
    showChevron?: boolean;
    chevronSide?: "start" | "end";
    trigger: React.ReactNode;
    children: React.ReactNode;
    className?: string;
}
export declare const ToneCollapsible: React.ForwardRefExoticComponent<ToneCollapsibleProps & React.RefAttributes<HTMLDivElement>>;
declare const Collapsible: React.ForwardRefExoticComponent<ToneCollapsibleProps & React.RefAttributes<HTMLDivElement>>;
export type CollapsibleProps = ToneCollapsibleProps;

export type ToneInputSize = "sm" | "md" | "lg";
export type ToneInputSurface = "default" | "ghost";
export interface ToneInputProps extends Omit<React.InputHTMLAttributes<HTMLInputElement>, "size"> {
    size?: ToneInputSize;
    surface?: ToneInputSurface;
    htmlSize?: number;
    leadingIcon?: React.ReactNode;
    startAdornment?: React.ReactNode;
    trailing?: React.ReactNode;
    endAdornment?: React.ReactNode;
    clearable?: boolean;
    onClear?: () => void;
    togglePassword?: boolean;
    error?: string | boolean | null;
    locale?: ToneLocale;
    wrapperClassName?: string;
}
export declare const ToneInput: React.ForwardRefExoticComponent<ToneInputProps & React.RefAttributes<HTMLInputElement>>;
declare const Input: React.ForwardRefExoticComponent<ToneInputProps & React.RefAttributes<HTMLInputElement>>;
export type InputProps = ToneInputProps;

export interface ToneListGroupProps extends Omit<React.HTMLAttributes<HTMLDivElement>, "title"> {
    /** Optional concise group header label. */
    title?: React.ReactNode;
    /** Optional concise group footnote beneath the card. */
    footer?: React.ReactNode;
    /** `"inset"` renders an iOS Inset Grouped rounded card; `"plain"` renders edge-to-edge rails. */
    variant?: "inset" | "plain";
}
/**
 * iOS Inset Grouped / Settings list container (`ToneListGroup`) pairing generous touch rows
 * with quiet tonal surface separation and hairline internal dividers.
 */
declare const ToneListGroup: React.ForwardRefExoticComponent<ToneListGroupProps & React.RefAttributes<HTMLDivElement>>;
export type ToneListCellDensity = "compact" | "default" | "spacious";
export interface ToneListCellProps extends Omit<React.HTMLAttributes<HTMLDivElement>, "title" | "onClick"> {
    title: React.ReactNode;
    description?: React.ReactNode;
    value?: React.ReactNode;
    leadingIcon?: React.ReactNode;
    /** Wrap `leadingIcon` in a subtle rounded tile (default `true`). Set `false` for avatars/radios. */
    iconSurface?: boolean;
    /** Interactive or decorative trailing slot rendered as a sibling (never nested inside `<button>`/`<a>`). */
    trailing?: React.ReactNode;
    /** Allow multi-line wrapping for CJK/long titles & descriptions (default `false`). */
    wrap?: boolean;
    density?: ToneListCellDensity;
    /** Render a trailing disclosure chevron (defaults to `true` when `onClick` or `href` is set). */
    showChevron?: boolean;
    /** Destructive red text styling (e.g. Sign out / Delete account). */
    destructive?: boolean;
    disabled?: boolean;
    href?: string;
    onClick?: () => void;
    haptic?: boolean;
    className?: string;
}
/**
 * Native mobile & desktop settings list cell (`ToneListCell`).
 * Uses a stretched overlay `<button>`/`<a>` action layer so interactive `trailing` controls
 * (switches, buttons, menus) never become illegally nested inside another interactive element.
 */
export declare const ToneListCell: React.ForwardRefExoticComponent<ToneListCellProps & React.RefAttributes<HTMLDivElement>>;
declare const ListGroup: React.ForwardRefExoticComponent<ToneListGroupProps & React.RefAttributes<HTMLDivElement>>;
declare const ListCell: React.ForwardRefExoticComponent<ToneListCellProps & React.RefAttributes<HTMLDivElement>>;

export type ToneSpinnerSize = "xs" | "sm" | "md" | "lg";
export interface ToneSpinnerProps extends React.HTMLAttributes<HTMLSpanElement> {
    size?: ToneSpinnerSize;
    label?: string;
    locale?: ToneLocale;
}
/**
 * Lightweight precision SVG loading spinner with optical stroke calibration and deduplicated
 * bilingual status semantics.
 */
export declare const ToneSpinner: React.ForwardRefExoticComponent<ToneSpinnerProps & React.RefAttributes<HTMLSpanElement>>;
declare const Spinner: React.ForwardRefExoticComponent<ToneSpinnerProps & React.RefAttributes<HTMLSpanElement>>;
export type SpinnerProps = ToneSpinnerProps;
export type SpinnerSize = ToneSpinnerSize;

export interface ToneTextareaProps extends React.TextareaHTMLAttributes<HTMLTextAreaElement> {
    size?: "sm" | "md" | "lg";
    surface?: "default" | "ghost";
    showCount?: boolean;
    autoResize?: boolean;
    error?: string | boolean | null;
}
export declare const ToneTextarea: React.ForwardRefExoticComponent<ToneTextareaProps & React.RefAttributes<HTMLTextAreaElement>>;
declare const Textarea: React.ForwardRefExoticComponent<ToneTextareaProps & React.RefAttributes<HTMLTextAreaElement>>;
export type TextareaProps = ToneTextareaProps;

export interface ToneTimelineItem {
    id: string;
    title: string;
    time: string;
    detail?: string;
    icon?: React.ReactNode;
    badge?: React.ReactNode;
    meta?: React.ReactNode;
    /** Semantic event tone (`"destructive"` canonical; `"danger"` kept as backward-compatible alias). */
    tone?: "neutral" | "success" | "info" | "warning" | "destructive" | "danger" | "ai";
}
export interface ToneTimelineProps extends React.HTMLAttributes<HTMLOListElement> {
    items: ReadonlyArray<ToneTimelineItem>;
    /** Opt-in bounded stagger entrance on initial mount (<= 150ms cap; default `false` for calm first paint). */
    animateOnMount?: boolean;
    className?: string;
}
export declare const ToneTimeline: React.ForwardRefExoticComponent<ToneTimelineProps & React.RefAttributes<HTMLOListElement>>;
declare const Timeline: React.ForwardRefExoticComponent<ToneTimelineProps & React.RefAttributes<HTMLOListElement>>;
export type TimelineItem = ToneTimelineItem;
export type TimelineProps = ToneTimelineProps;

export type ToneEmptyIllustrationVariant = "empty" | "search" | "error" | "inbox" | "offline" | "forbidden" | "not-found" | "rate-limited";
/**
 * Minimalist architectural SVG illustrations for empty, search, error, inbox, offline, forbidden, and not-found states.
 * Uses pure --tone-* semantic tokens for automatic Light/Dark parity and zero external assets.
 */
declare function ToneEmptyIllustration({ variant, className, }: {
    variant?: ToneEmptyIllustrationVariant;
    className?: string;
}): React.JSX.Element;
export declare function ToneEmptyState({ ref, icon, illustration, title, headingAs, description, action, secondaryAction, compact, role, className, style, ...rest }: Omit<React.HTMLAttributes<HTMLDivElement>, "title"> & {
    ref?: React.Ref<HTMLDivElement>;
    icon?: React.ReactNode;
    illustration?: ToneEmptyIllustrationVariant;
    title: React.ReactNode;
    /** Semantic heading element for the empty-state title (default `"div"`). */
    headingAs?: "div" | "h2" | "h3" | "h4";
    description?: React.ReactNode;
    action?: React.ReactNode;
    secondaryAction?: React.ReactNode;
    compact?: boolean;
    className?: string;
}): React.JSX.Element;

export declare const TONE_ICON_STROKE: 1.5;
export declare const TONE_ICON_SIZES: Readonly<Record<"xs" | "sm" | "md" | "lg" | "xl", number>>;
type IconProps = { size?: number; strokeWidth?: number; absoluteStrokeWidth?: boolean; className?: string };
export declare const LucideProvider: React.ComponentType<React.PropsWithChildren<IconProps>>;
export declare const ArrowLeft: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const ArrowUp: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const BookOpen: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const ChevronDown: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const CircleCheck: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const CircleAlert: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Clock: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const ClipboardCheck: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const ClipboardList: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Copy: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Download: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const FileText: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Folder: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const FolderOpen: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const GitBranch: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const History: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Inbox: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Layers: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Menu: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const MessageCircle: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Plus: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const RotateCcw: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Search: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Send: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const Undo2: React.ComponentType<IconProps & React.AriaAttributes>;
export declare const X: React.ComponentType<IconProps & React.AriaAttributes>;
