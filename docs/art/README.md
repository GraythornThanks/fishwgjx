# 小窗操作与实测

[总览](../../README.md) · [玩法](../01-game-design.md) · [验收](../04-delivery.md)

以下画面来自联机版的独立测试世界。每张图均由浏览器在指定窗口里直接截取。这里的尺寸指网页实际可用空间，不含浏览器工具栏。

## 480 × 320 小窗

顶栏保留金属、时产、行动点、托管与速览。底栏为建造、队列、托管和更多。地图保留 480 × 228 像素，点空地移动，拖动平移，滚轮或双指缩放。在「更多」中可找到战区图、今日安排和战报。

![四人世界中的初始家园](demo-small.png)

**触屏连墙。** 选择围墙后点起点和终点，或沿直线拖动。确认前先看格数、总价和冲突提示。切进速览不会扣费，回到地图时主机再检查一次地块。

![六格围墙，确认前预览费用和位置](placement-480x320.png)

**离线试算。** 在托管里改好草案，先对照两个方案。示例中库存一直增长，保留额度设得太高使任务无法开工，可以直接返回计划调整。

![托管试算对比未来七天的库存](outlook-480x320.png)

## 360 × 640 世界进度

点「更多 → 世界进度」。图中第四席暂停了建筑与科研，已经积累 3 份补助。上方可查下座外岛和个人差距，下面的三行对应世界升档的三个检查日。「托管试算」可以查看维持当前开关一周后的发展点。

![错峰登录时核对补助与折光岛开放时间](progress-360x640.png)

## 320 × 280 行军选择

两种方案同时显示最后一段路线和预计拦截次数。示例中右侧绕行更远，两条路线都受开服世界 10 分钟最低预警限制，所以在 25 倍速下都显示 24 秒。真正到达前仍可能遇到未侦察的工事。

![小窗口内并排比较直达和绕行的拦截次数](approach-320x280.png)

## 320 × 180 速览

宽度小于 320 或高度小于 280 时自动收起地图。也可以在任意大窗口点「速览」。速览仍能操作队列、查看预警、调整托管和打开今日安排。待确认的操作需要本人提交。只要窗口够大就能恢复地图。

![已安排训练，消息和今日安排同时显示](glance-320x180.png)

![不开地图就能处理第一座额外矿站](brief-320x180.png)

## 竖屏和桌面

宽度不超过 740 或高度不超过 440 时使用四项底栏。宽度不超过 900 或高度不超过 550 时隐藏部分桌面辅助信息。宽度不超过 431 时操作面板铺满可用宽度，地图暂停绘制。面板内部滚动，页面保持在同一位置。

[竖屏升级队列](queue-360x640.png)。在「战报 → 前线指挥与战斗回顾」展开已录制的记录，打开回放可逐轮查看战术、双方战损和命中明细。系统启用减弱动态效果时，画面停在接敌位置，等待手动播放。

![竖屏逐轮回放](replay-360x640.png)

[桌面四席联机](demo-desktop.png) · [基地防御](defense-480x320.png) · [雾海岛](island-480x320.png)

切换窗口会释放按键和指针，关闭或隐藏页面会断开该页的实时连接。已经提交的导航、部队和托管仍在主机运行。重新激活页面时先获取最新状态。预警只在游戏内显示，不弹系统通知。

## 复验截图

在项目根目录构建后运行以下命令。每个场景自动建立隔离主机和临时数据库。

```sh
DEMO_SHOTS=/tmp/wgjx-shots ./scripts/test-browser.sh demo placement brief outlook sizes layers replay approach
```

[尺寸测试](../../tests/sizes.mjs)会切换 7 种入场尺寸和 22 次游戏窗口尺寸，核对顶栏、底栏、满仓金额、缩放、回执位置、画布与连接数量。[触控测试](../../tests/placement.mjs)覆盖两点选墙、预检、双指缩放和取消。[绘制测试](../../tests/render.mjs)检查后台停绘、视口变化和下载体积。

## 旧版素材归档

[星体概念图](planet-study.png)是 v0.1 的美术试稿，由内置 imagegen 工具生成。原图与提示词留作历史参考，不作为当前像素地表、建筑或单位素材，也不打入发行包。

<details>
<summary>生成提示词原文</summary>

```text
Use case: stylized-concept. Asset type: original premium space strategy game sprite atlas of EIGHT DIFFERENT PLANETS AND ONE SUN, square 1:1 file, on pure black #000000 background, no stars or noise outside the objects. An exact evenly spaced 3 by 3 grid, NO drawn grid. Nine isolated separate round celestial bodies with large gaps, all fully visible. Their centers must be at (1/6, 1/6), (1/2, 1/6), (5/6, 1/6) and respective next rows. All same body size, diameter 23 percent of full image width. No text or typography anywhere.
Style: stunning AAA cinematic realistic 3D rendered game illustrations, richly detailed tactile textures, epic dramatic lighting coming from UPPER LEFT, deep near-black shadow turning across bottom right quarter, bold saturated colors, glossy luminous atmospheric rim on sunlit side. Extremely crisp, legible when reduced to small sizes. Rich organic contrasts, high production art direction. All worlds are concentric perfectly circular silhouettes, no moons.
Top row, left to right: (1) vibrant beautiful azure-blue ocean Earth-like world with archipelagos of varied green rocky continents, swirls of white weather clouds, thin aqua atmospheric glow, luminous gold night city lights on shadow side. (2) burnt orange and vermilion rocky canyon world, black craters, Mars-like. (3) brilliant glacial cyan ice planet with deep blue cracks, snowy pale ice plates.
Middle row, left to right: (4) vivid indigo-purple turbulent gas giant with lavender cloud streaks. (5) a brilliant glowing golden yellow SUN with blazing white core, textured incandescent plasma surface, magnificent fiery flares in a short corona that fades into pure black space before the cell boundary. (6) a slightly smaller ochre honey and sandstone striped SATURN with a spectacular wide tilted thin ellipse ring belt in creamy champagne-gold going from lower left to upper right, including rings fits entirely inside its cell.
Bottom row, left to right: (7) dark charcoal volcanic world with distinct striking veins and lakes of glowing orange-hot lava. (8) exotic lush emerald and turquoise green world with vibrant oceans and clouds. (9) rugged slate and silver gray cratered rocky moon, dark side in shadow.
Strictly no labels, no framing, no background detail, no markings, floating on black. World 6 is the only one with rings. Nine separate sprites.
```

</details>
