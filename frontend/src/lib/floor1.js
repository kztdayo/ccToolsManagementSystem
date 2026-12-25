// The machining floor (1F) as laid out in docs/kougu7.html: the map is fixed.
export const FLOOR = {
  "name": "1F 加工フロア",
  "width": 1000,
  "height": 640
}

export const AREAS = [
  {
    "id": "wood",
    "name": "木工エリア",
    "color": "#f59e0b",
    "x": 40,
    "y": 50,
    "width": 430,
    "height": 260
  },
  {
    "id": "metal",
    "name": "金工エリア",
    "color": "#64748b",
    "x": 510,
    "y": 50,
    "width": 450,
    "height": 260
  },
  {
    "id": "hand",
    "name": "一般手工具・測定エリア",
    "color": "#10b981",
    "x": 40,
    "y": 345,
    "width": 920,
    "height": 250
  }
]

export const SHELVES = [
  {
    "id": "A-1",
    "areaId": "wood",
    "name": "木工電動工具棚 A-1",
    "x": 70,
    "y": 110,
    "width": 170,
    "height": 74,
    "tiers": 5
  },
  {
    "id": "A-2",
    "areaId": "wood",
    "name": "木工手工具・クランプ棚 A-2",
    "x": 270,
    "y": 110,
    "width": 170,
    "height": 74,
    "tiers": 4
  },
  {
    "id": "B-1",
    "areaId": "metal",
    "name": "金工電動工具棚 B-1",
    "x": 540,
    "y": 110,
    "width": 180,
    "height": 74,
    "tiers": 4
  },
  {
    "id": "B-2",
    "areaId": "metal",
    "name": "溶接・安全保護具棚 B-2",
    "x": 750,
    "y": 110,
    "width": 180,
    "height": 74,
    "tiers": 3
  },
  {
    "id": "C-1",
    "areaId": "hand",
    "name": "一般手工具ラック C-1",
    "x": 90,
    "y": 420,
    "width": 220,
    "height": 78,
    "tiers": 5
  },
  {
    "id": "C-2",
    "areaId": "hand",
    "name": "精密測定・墨出し棚 C-2",
    "x": 390,
    "y": 420,
    "width": 220,
    "height": 78,
    "tiers": 4
  }
]

export const OBJECTS = [
  {
    "id": "OBJ-001",
    "type": "desk",
    "label": "木工作業台",
    "x": 110,
    "y": 210,
    "width": 220,
    "height": 66,
    "color": "#fde68a",
    "memo": "クランプ作業用"
  },
  {
    "id": "OBJ-002",
    "type": "machine",
    "label": "ボール盤",
    "x": 560,
    "y": 210,
    "width": 90,
    "height": 70,
    "color": "#cbd5e1",
    "memo": "安全講習必須"
  },
  {
    "id": "OBJ-003",
    "type": "desk",
    "label": "組立・検査机",
    "x": 670,
    "y": 420,
    "width": 230,
    "height": 78,
    "color": "#e2e8f0",
    "memo": ""
  },
  {
    "id": "OBJ-004",
    "type": "door",
    "label": "正面入口",
    "x": 450,
    "y": 604,
    "width": 100,
    "height": 32,
    "color": "#38bdf8",
    "memo": ""
  }
]

export const TAGS = [
  {
    "id": "green",
    "label": "緑シール（自由貸出）",
    "color": "#16a34a",
    "rule": "学生証・利用者証の提示で貸出可能。館外持ち出し可、原則7日以内返却。"
  },
  {
    "id": "yellow",
    "label": "黄シール（安全講習必須）",
    "color": "#d97706",
    "rule": "センター実施の安全講習修了者のみ利用・貸出可能。原則3日以内返却。"
  },
  {
    "id": "red",
    "label": "赤シール（館内専用）",
    "color": "#dc2626",
    "rule": "館外持ち出し厳禁。作業終了後は必ず当日中に元の棚・段へ返却してください。"
  },
  {
    "id": "blue",
    "label": "青シール（要相談・予約制）",
    "color": "#2563eb",
    "rule": "精密機器・高額機材のため、スタッフへの事前相談および予約が必要です。"
  }
]
