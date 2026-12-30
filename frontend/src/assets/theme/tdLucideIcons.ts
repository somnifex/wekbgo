import { h, markRaw, defineComponent } from 'vue'
import {
  type LucideIcon,
  ArrowUpToLine, Calendar, Check, ChevronDown, ChevronFirst, ChevronLast, ChevronLeft,
  ChevronRight, ChevronUp, ChevronsLeft, ChevronsRight, Circle, CircleAlert, CircleCheck,
  CircleChevronRight, CircleHelp, CircleX, Clock3, Copy, Ellipsis, Eye,
  EyeOff, File, FileSpreadsheet, FileText, Filter, Inbox, Info, Minus,
  PencilLine, Plus, Presentation, Search, Settings, SquareMinus, SquarePlus,
  Trash2, TriangleAlert, Upload, Video, X,
} from 'lucide-vue-next'

// 保留 TDesign 的图标类，输入框、树和分页组件通过这些类控制状态与尺寸。
const icon = (component: LucideIcon, name: string) => () => h(component, {
  class: 't-icon t-icon-' + name,
  width: '1em',
  height: '1em',
  strokeWidth: 1.8,
  'aria-hidden': true,
})

export const tdLucideIcons = {
  AddIcon: icon(Plus, 'add'),
  AddRectangleIcon: icon(SquarePlus, 'add-rectangle'),
  ArrowTriangleDownFilledIcon: icon(ChevronDown, 'arrow-triangle-down-filled'),
  ArrowTriangleUpFilledIcon: icon(ChevronUp, 'arrow-triangle-up-filled'),
  BacktopIcon: icon(ArrowUpToLine, 'backtop'),
  BrowseIcon: icon(Eye, 'browse'),
  BrowseOffIcon: icon(EyeOff, 'browse-off'),
  CalendarIcon: icon(Calendar, 'calendar'),
  CaretRightSmallIcon: icon(ChevronRight, 'caret-right-small'),
  CheckCircleFilledIcon: icon(CircleCheck, 'check-circle-filled'),
  CheckIcon: icon(Check, 'check'),
  ChevronDownIcon: icon(ChevronDown, 'chevron-down'),
  ChevronLeftDoubleIcon: icon(ChevronsLeft, 'chevron-left-double'),
  ChevronLeftIcon: icon(ChevronLeft, 'chevron-left'),
  ChevronRightCircleIcon: icon(CircleChevronRight, 'chevron-right-circle'),
  ChevronRightDoubleIcon: icon(ChevronsRight, 'chevron-right-double'),
  ChevronRightIcon: icon(ChevronRight, 'chevron-right'),
  ChevronUpIcon: icon(ChevronUp, 'chevron-up'),
  CloseCircleFilledIcon: icon(CircleX, 'close-circle-filled'),
  CloseIcon: icon(X, 'close'),
  DeleteIcon: icon(Trash2, 'delete'),
  Edit1Icon: icon(PencilLine, 'edit-1'),
  EllipsisIcon: icon(Ellipsis, 'ellipsis'),
  ErrorCircleFilledIcon: icon(CircleAlert, 'error-circle-filled'),
  ErrorIcon: icon(TriangleAlert, 'error'),
  FileCopyIcon: icon(Copy, 'file-copy'),
  FileExcelIcon: icon(FileSpreadsheet, 'file-excel'),
  FileIcon: icon(File, 'file'),
  FilePdfIcon: icon(FileText, 'file-pdf'),
  FilePowerpointIcon: icon(Presentation, 'file-powerpoint'),
  FileWordIcon: icon(FileText, 'file-word'),
  FilterIcon: icon(Filter, 'filter'),
  HelpCircleFilledIcon: icon(CircleHelp, 'help-circle-filled'),
  InfoCircleFilledIcon: icon(Info, 'info-circle-filled'),
  MinusRectangleIcon: icon(SquareMinus, 'minus-rectangle'),
  PageFirstIcon: icon(ChevronFirst, 'page-first'),
  PageLastIcon: icon(ChevronLast, 'page-last'),
  RemoveIcon: icon(Minus, 'remove'),
  RoundIcon: icon(Circle, 'round'),
  SearchIcon: icon(Search, 'search'),
  SettingIcon: icon(Settings, 'setting'),
  TimeFilledIcon: icon(Clock3, 'time-filled'),
  TimeIcon: icon(Clock3, 'time'),
  UploadIcon: icon(Upload, 'upload'),
  VideoIcon: icon(Video, 'video'),
}

// TDesign Empty 的全局图片配置接受带 setup 的组件。
export const tdEmptyImage = markRaw(defineComponent({
  setup: () => () => h(Inbox, { class: 'app-empty-icon', width: '1em', height: '1em', strokeWidth: 1.6, 'aria-hidden': true }),
}))
