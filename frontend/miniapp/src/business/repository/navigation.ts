import {
  BookOpen,
  ChartNoAxesCombined,
  LayoutDashboard,
  CircleDot,
  MessagesSquare,
  Tags,
  Flag,
  History,
  Layers,
  Package,
} from "lucide-react";

export const navigation = [
  { key: "overview", title: "總覽", icon: LayoutDashboard },
  { key: "issues", title: "問題", icon: CircleDot },
  { key: "spaces", title: "空間", icon: Layers },
  { key: "objects", title: "物件", icon: Package },
  { key: "discussions", title: "討論", icon: MessagesSquare },
  { key: "labels", title: "標籤", icon: Tags },
  { key: "milestones", title: "里程碑", icon: Flag },
  { key: "wiki", title: "Wiki", icon: BookOpen },
  { key: "insights", title: "洞察", icon: ChartNoAxesCombined },
  { key: "audit", title: "稽核", icon: History },
];
