# 让游戏在电脑角落也能玩

[总览](../../README.md) · [玩法](../01-game-design.md) · [验收](../04-delivery.md) · v0.3

**首先照顾边工作边看一眼的场景。** 用普通浏览器小窗就能玩，随时能停手。日常操作只要一只手和鼠标，手机竖屏、横屏和分屏沿用相同的操作路径。无需全屏、另装客户端或反复收取资源。

下面是 Vue 3 与 Phaser 4 布局样例的原尺寸截图。数据为示例，用于判断可读性和操作空间。正式联机功能与美术尚未完成。

**480 × 320 小窗**　顶栏高 44，底栏高 48，中间留出 480 × 228 的地图。

![小窗内的金属时产、托管、机甲基地和四个操作入口](window-480x320.png)

**320 × 180 速览**　忙时只看进度，无需保持地图渲染。

![速览内的库存、托管状态、建设与科研剩余时间和前线提示](glance-320x180.png)

另见[小窗放置预览](placement-480x320.png)、[竖屏队列面板](queue-360x640.png)和[样例的验证范围](../05-setup.md)。

## 1. 看可用空间切换布局

以下均为内容区的 CSS 像素，扣除浏览器工具栏和设备安全区。先判速览，再判常规，其余走小窗。用户主动选择速览时优先保留，自动切入后放大则自动恢复地图。

| 布局 | 判断条件 | 核心体验 |
| --- | --- | --- |
| 速览 | 宽不足 320 或高不足 280，或手动点「速览」 | 以 320 × 180 为目标。收起画布，只读显示金属和时产、托管、队列进度及预警。空间足够时点「地图」原位返回 |
| 小窗 | 宽至少 320、高至少 280，且未达到常规条件 | 优先验证 480 × 320、640 × 360 和 360 × 640。单指或鼠标即可移动、摆放、排队和改托管。功能分层，保留地图面积 |
| 常规 | 宽至少 960 且高至少 540 | 顶栏补回世界等级、行动点、在线人数。允许侧面展开详情和小地图，仍有一键速览 |

浏览器缩放、拖动窗口、切换横竖屏时重新排版，文字与点击区保留尺寸。始终保留同一份玩家状态、镜头中心和缩放。页面本身不横向滚动，长队列或战报只在面板内部滚动。极小窗口内容放不下时允许摘要纵向滚动。

## 2. 小窗操作

- **顶栏**保留金属、每小时产量、托管状态及速览入口。普通信息收进「更多」。断线时显示数据过期且禁用下令，避免把旧余额或旧战况当成现状。
- **中间区域**留给地图。浏览时点空地移动，拖动平移，点建筑查看。滚轮、双指或屏幕按钮均能缩放，点归位找回机甲。面板打开时不得漏点到地图。
- **底栏**只放「建造、队列、托管、更多」。队列合并展示建造、科研和训练，直接提供追加任务入口。更多包含部队、战报、世界信息与设置。常用面板一次点击打开、一次点击返回。小窗同时最多展示一个面板。
- **建造时**底栏原位换成费用、旋转、取消和确定。选格、拖动或点起终点只生成预览。确认按钮和取消按钮分开，冲突时标明格子及原因。必要时移动镜头避让遮挡，不在鼠标松开时扣费。
- **防误触**只在地图获得焦点时响应游戏快捷键。按钮有可读名称、焦点框和按下反馈。触控目标至少 44 × 44，主要状态文字至少 14 像素。没有仅靠悬停、右键或快捷键才能完成的操作。进攻、放弃据点和解除保护仍须明确确认。

## 3. 随时停手，回来能接上

| 情景 | 游戏应如何响应 |
| --- | --- |
| 只剩几秒钟 | 一眼看清库存、时产、工作队列和托管状态。正常生产不要求点击。队列为空时写明空闲，受阻时指出缺少的金属或前置条件 |
| 收起地图 | 切换速览只影响本地显示，不开关托管、不接管本人决定、不更改窗口大小。保持预警可见，按需回到地图处理 |
| 正在拖墙或按住移动键时切走 | 立刻停止移动，取消未提交的拖动，释放按键与指针。返回时不重放输入，不扣钱、不新增命令 |
| 切走时已经确认建造 | 保留待确认序号，从主机回执核对。结果不明确时不重复扣款，回到原处显示成功或冲突原因 |
| 收到完工或进攻消息 | 默认静音。普通完工合并成未读计数，受袭保留地点和剩余时间。只在游戏内提示，不抢焦点、不弹系统通知、不自动切镜头 |
| 回到游戏 | 先同步，显示离开期间金属净变化、完工、受袭与保护的短摘要。详细报告按需展开，不用逐条关弹窗 |

地图使用低饱和草地与岩层，角色、建筑和矿脉用清晰的像素轮廓。选址时显示局部网格、出口箭头与射程。合法位置用轮廓，冲突加叉号和文字，阵营配旗标。尊重减弱动态效果偏好。后台与速览暂停绘图，游戏进度由服务器负责。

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
