# 张量积的误差与秩

虚空终端 · 数学示例 02　｜　教学手记

## §1　维数从哪一步进入误差

设 $d\ge1$，各因子 $g_j,v_j$ 都属于实 $L^2([0,1])$，且 $\|g_j\|_2=\|v_j\|_2=1$。在 $Q_d=[0,1]^d$ 上令

$$G(x)=\prod_{j=1}^d g_j(x_j),\qquad V(x)=\prod_{j=1}^d v_j(x_j).$$

把 $G$ 的因子从左到右逐一换成 $v_j$。第 $j$ 次替换时，两相邻乘积的差包含因子 $g_j-v_j$，另有 $d-1$ 个单位因子。Tonelli 定理使乘积的平方范数分解为各因子平方范数的乘积。再用三角不等式得

$$\|G-V\|_2\le\sum_{j=1}^d\|g_j-v_j\|_2\le d\delta,$$

其中 $\delta=\max_j\|g_j-v_j\|_2$。各项误差是否真的能按同一个方向累积？单位范数还提供了内积信息。## §2　单位因子的平方误差

定理 1　在 §1 的条件下，有

$$\|G-V\|_2^2\le\sum_{j=1}^d\|g_j-v_j\|_2^2\le d\delta^2.$$

证明　记 $a_j=\langle g_j,v_j\rangle$。由 Cauchy–Schwarz 不等式，$|a_j|\le1$ 且 $\int|g_j v_j|\le1$。所以各坐标乘积可积，Fubini 定理给出 $\langle G,V\rangle=\prod_j a_j$。再由 $\|G\|_2=\|V\|_2=1$，得到

$$\|G-V\|_2^2=2\left(1-\prod_{j=1}^d a_j\right),\qquad \|g_j-v_j\|_2^2=2(1-a_j).$$

设 $P_0=1$，$P_j=\prod_{i=1}^j a_i$。因为 $P_{j-1}\le1$ 且 $1-a_j\ge0$，即使某些 $a_i$ 为负也有

$$1-P_d=\sum_{j=1}^d(P_{j-1}-P_j)=\sum_{j=1}^d P_{j-1}(1-a_j)\le\sum_{j=1}^d(1-a_j).$$

两边乘以 2，代入平方范数恒等式即得结论。## §3　这个维数因子还能改小吗

固定 $d$，取 $e(x)=1$，$h(x)=\sqrt{12}(x-1/2)$。由 $\int_0^1 h=0$ 和 $\int_0^1 h^2=1$ 知 $e,h$ 正交归一。每个坐标都取 $g_j=e$ 与 $v_j=e\cos t+h\sin t$，其中 $0<t<\pi/2$。

此时 $\|v_j\|_2=1$，$a_j=\cos t$。由 §2 的恒等式，

$$\frac{\|G-V\|_2^2}{\delta^2}=\frac{1-(\cos t)^d}{1-\cos t}=\sum_{k=0}^{d-1}(\cos t)^k\longrightarrow d\quad(t\downarrow0).$$

所以在统一不等式 $\|G-V\|_2\le C_d\delta$ 中，最小常数恰为 $\sqrt d$。这一结论针对单个乘积的扰动，不能据此推出逼近任意给定函数的最小秩。## §4　从一个乘积到有限秩逼近

设 $f\ne0$ 是 $Q_d$ 上单位乘积字典的积分，表示测度的全变差为 $M$，并满足《Barron 积分的有限项逼近》§2 的可测性条件。记 $\kappa=M/\|f\|_2$。

推论 2　对每个正整数 $p$，存在 $u_p=\sum_{k=1}^p c_kG_k$。对每个 $G_k$，若能将其所有因子分别替换为误差至多 $\delta$ 的单位因子，得到乘积 $V_k$，则 $v_p=\sum_k c_kV_k$ 满足

$$\frac{\|f-v_p\|_2}{\|f\|_2}\le\sqrt{\frac{\kappa^2-1}{p}}+\kappa\sqrt d\,\delta.$$

证明　由配套手记的定理 1，选取 $\|f-u_p\|_2^2\le(M^2-\|f\|_2^2)/p$ 且 $\sum_k|c_k|=M$ 的同一组乘积与系数。由本篇定理 1，

$$\|u_p-v_p\|_2\le\sum_k|c_k|\|G_k-V_k\|_2\le M\sqrt d\,\delta.$$

两部分误差相加再除以 $\|f\|_2$ 即得。$v_p$ 仍由 $p$ 个乘积相加，故分离秩至多为 $p$。允许系数吸收到一元因子中。## §5　如何给一元网络分配精度

给定 $0<\varepsilon<1$，把相对误差预算平分。取

$$p\ge\max\left\{1,\left\lceil\frac{4(\kappa^2-1)}{\varepsilon^2}\right\rceil\right\},\qquad \delta\le\frac{\varepsilon}{2\kappa\sqrt d}.$$

推论 2 的两项分别至多为 $\varepsilon/2$。如果实际网络输出 $w$ 对单位目标 $g$ 的误差至多为 $\eta<1$，则反三角不等式给出 $\|w\|_2\ge1-\eta>0$。将其归一化为 $v=w/\|w\|_2$，有

$$\|v-g\|_2\le|1-\|w\|_2|+\|w-g\|_2\le2\eta.$$

若允许缩放输出，取 $\eta\le\varepsilon/(4\kappa\sqrt d)$ 即可。这里尚未估计达到 $\eta$ 所需的一元网络宽度，也未证明 $\kappa$ 随维数一致有界。

延伸问题　固定一元因子的正则性与激活函数后，能否把这个精度要求换成总参数量的上界？

相关文献　Yifan Wang、Pengzhan Jin、Hehu Xie 的 Tensor Neural Network and Its Numerical Integration（arXiv:2207.02754v4，式 (3)）给出标量输出 TNN 的乘积求和结构。本手记在这一结构上单独讨论归一化因子的误差传播。

https://arxiv.org/abs/2207.02754v4
