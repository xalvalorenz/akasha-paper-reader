# Barron 积分的有限项逼近

虚空终端 · 数学示例 01　｜　教学手记

## §1　为什么误差之外还要管系数

一个积分可以混合无穷多个函数。一旦只允许使用 $p$ 个函数，最直接的问题就是能把误差压到多小。若这 $p$ 个函数还要交给下一步算法处理，它们各自的误差会被系数放大。

设 $H$ 是实 Hilbert 空间，$u_p=\sum_{k=1}^p c_k\phi_k$。当每个 $\phi_k$ 都被误差至多为 $\delta$ 的 $\tilde\phi_k$ 替换时，三角不等式给出

$$\left\|u_p-\sum_{k=1}^p c_k\tilde\phi_k\right\|\le\delta\sum_{k=1}^p|c_k|.$$

只要在给定的和式中加上 $A\phi-A\phi$，所表示的函数就保持不变，系数绝对值之和却能任意大。逼近误差本身不能控制一个给定表示的稳定性。

接下来构造一组系数，同时保证逼近精度和稳定性。## §2　有限项逼近定理

设 $\Theta$ 是非空可测空间，$\mu$ 是其上的有限实有符号测度。记 $|\mu|$ 为全变差测度，$M=|\mu|(\Theta)$。设 $\theta\mapsto\phi_\theta\in H$ 强可测，且 $\|\phi_\theta\|\le1$。由于 $\int\|\phi_\theta\|\,d|\mu|\le M$，Bochner 积分 $f=\int\phi_\theta\,d\mu$ 存在。

定理 1　对任意正整数 $p$，存在允许重复的 $\theta_1,\ldots,\theta_p$ 与实数 $c_1,\ldots,c_p$，使 $u_p=\sum_{k=1}^p c_k\phi_{\theta_k}$ 同时满足

$$\|f-u_p\|^2\le\frac{M^2-\|f\|^2}{p},\qquad \sum_{k=1}^p|c_k|=M.$$

定义依赖字典 $\Phi=(\phi_\theta)$ 的表示代价 $B_\Phi(f)$，即所有表示 $f$ 的此类测度的全变差下确界。定理中的 $M$ 对应一份给定表示，未假设下确界可达。

对于 $H=L^2([0,1]^d)$，取 $\phi_{b,c}(x)=\max\{0,b\cdot x+c\}$，并令 $\|b\|_1+|c|=1$。由于 $|b\cdot x+c|\le1$，字典满足单位球条件。这就是一类 Barron 型积分表示。## §3　证明第一步　按绝对质量采样

若 $M=0$，则 $\mu=0$，取所有系数为零即可。以下令 $M>0$。由 Jordan 分解，可以写成 $d\mu=s\,d|\mu|$，其中 $s$ 取值于 $\{-1,1\}$。

令 $P=|\mu|/M$。按概率测度 $P$ 取参数 $\theta$，定义随机向量 $X=M s(\theta)\phi_\theta$。于是

$$\mathbb E X=M\int s(\theta)\phi_\theta\,dP(\theta)=f,\qquad \|X\|\le M.$$

在乘积概率空间上取 $p$ 个独立同分布副本 $X_k$，令 $U_p=p^{-1}\sum_k X_k$。此时每个系数 $c_k=M s(\theta_k)/p$ 的绝对值都等于 $M/p$。无论采到哪一组参数，系数绝对值之和都等于 $M$。

现在只剩误差。直接估计 $\|U_p-f\|\le p^{-1}\sum_k\|X_k-f\|$，再取期望，右侧会化为 $\mathbb E\|X-f\|$，看不到 $p$ 带来的改善。需要一种能利用独立性和正负抵消的计算。## §4　证明第二步　展开误差平方

记 $Y_k=X_k-f$。它们独立、均值为零，并且 $\|Y_k\|\le2M$。对 $i\ne j$，内积绝对值至多为 $4M^2$。独立性使二者联合分布为乘积，Fubini 定理允许先对一个变量积分，得到

$$\mathbb E\langle Y_i,Y_j\rangle=\langle\mathbb E Y_i,\mathbb E Y_j\rangle=0.$$

对角项满足

$$\mathbb E\|X-f\|^2=\mathbb E\|X\|^2-2\langle\mathbb E X,f\rangle+\|f\|^2=\mathbb E\|X\|^2-\|f\|^2.$$

所以

$$\mathbb E\|U_p-f\|^2=\frac1{p^2}\sum_{i,j=1}^p\mathbb E\langle Y_i,Y_j\rangle=\frac{\mathbb E\|X\|^2-\|f\|^2}{p}\le\frac{M^2-\|f\|^2}{p}.$$

至少有一组样本的误差平方不超过这个上界，否则该误差平方与上界之差几乎处处严格为正，期望也严格为正，产生矛盾。固定这组样本，§3 的系数等式仍成立。定理得证。## §5　怎样读出复杂度

若 $f\ne0$，记 $\kappa=M/\|f\|\ge1$。给定 $0<\varepsilon<1$，使相对误差不超过 $\varepsilon$ 的一个充分条件是

$$p\ge\max\left\{1,\left\lceil\frac{\kappa^2-1}{\varepsilon^2}\right\rceil\right\}.$$

定理没有显式的维数因子，但对一族 $f_d$，还需估计 $\kappa_d$。更换积分表示可能降低 $M$。若只知道 $B_\Phi(f)$，对每个 $\eta>0$ 都能选到 $M<B_\Phi(f)+\eta$ 的表示，代入定理即可给出带 $\eta$ 的同时保证。

延伸问题　取 $H=L^2([0,1]^d)$，把每个字典元素改为单位一元因子的乘积。每个因子都存在实现误差时，$p$ 与一元精度应当如何分配？参见配套手记《张量积的误差与秩》§4。

相关文献　Weinan E、Chao Ma、Lei Wu 的 The Barron Space and the Flow-induced Function Spaces for Neural Network Models（arXiv:1906.08039v2，定理 4）给出两层网络的逼近误差与路径范数控制。本手记从固定的有符号测度出发推导抽象字典版本，采用不同的归一化与常数。

https://arxiv.org/abs/1906.08039v2
